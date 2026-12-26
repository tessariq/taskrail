package taskrail

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// validateVerificationEvidence keeps predecessor validation independent from
// wall-clock ordering. Reports are gitignored, producer-local files, so any of
// them may be missing: a clone, a cleanup, or a parallel worker leaves only some.
// Those present must be readable and must not contradict the task or its chain.
// `verify` publishes its report together with the task, and the loop checks a
// child's fresh report separately (T-491).
func (s *Service) validateVerificationEvidence(state *State, tasks []*Task) Violations {
	violations := make(Violations, 0)
	for _, task := range tasks {
		if task.Frontmatter.LastVerificationID == "" {
			continue
		}
		reports, err := s.verificationReports(task.Frontmatter.ID)
		if err == nil {
			err = validateTaskVerificationReports(task, reports)
		}
		if err != nil {
			violations = append(violations, newViolation(violationVerificationEvidence, s.violationTaskPath(task), "task %s verification evidence: %v", task.Frontmatter.ID, err))
		}
	}

	fm := state.Frontmatter
	match := canonicalStateVerification.FindStringSubmatch(fm.LastVerificationResult)
	if fm.LastVerificationID == "" || match == nil {
		return violations
	}
	tupleMismatch := newViolation(violationVerificationEvidence, s.reportedStatePath(),
		"state verification tuple must match the task latest verification tuple")
	result, taskID, at := match[1], match[2], match[3]
	task, ok := taskByID(tasks, taskID)
	if !ok {
		return append(violations, tupleMismatch)
	}
	meta := task.Frontmatter
	cleared := meta.Status == "completed" && meta.CompletionID != "" && meta.LastVerificationID == ""
	if cleared && fm.LastVerifiedCompletionID == "" {
		want := verificationNoteLine(at, result, fm.LastVerificationID, fm.LastVerificationPreviousID)
		if err := s.validateClearedVerification(task, want); err != nil {
			violations = append(violations, newViolation(violationVerificationEvidence, s.violationTaskPath(task), "task %s verification evidence: %v", taskID, err))
		}
	} else if meta.LastVerificationID != fm.LastVerificationID ||
		meta.LastVerificationPreviousID != fm.LastVerificationPreviousID ||
		meta.LastVerifiedCompletionID != fm.LastVerifiedCompletionID {
		violations = append(violations, tupleMismatch)
	}
	return violations
}

var verificationRecord = regexp.MustCompile(`^\s*-\s+\S+:\s+verification\s+\S+\s+id\b`)
var unboundVerificationNote = regexp.MustCompile(`^- (\S+): verification (pass|fail) id ([0-9a-f]{32}) previous (none|[0-9a-f]{32}) completion none$`)

// Complete clears the task tuple, not the repository history. Only the last
// appended verification can explain that history, even when timestamps tie.
// A report without a note proves nothing: another branch may have left it (T-491).
func (s *Service) validateClearedVerification(task *Task, want string) error {
	reports, err := s.verificationReports(task.Frontmatter.ID)
	if err != nil {
		return err
	}
	var chain []VerificationChainLink
	var latest string
	inNotes := false
	lines := markdownLinesWithoutFencedContent(task.Body)
	for i, line := range lines {
		if i > 0 && markdownSetextTextCandidate(lines[i-1]) && (markdownSetextH1Underline(line) || markdownSetextH2Underline(line)) {
			inNotes = false
		}
		if level, heading := markdownATXHeading(line); level == 1 || level == 2 {
			inNotes = level == 2 && heading == "Implementation Notes"
		}
		if !inNotes || !verificationRecord.MatchString(line) {
			continue
		}
		note := unboundVerificationNote.FindStringSubmatch(line)
		if note == nil {
			return fmt.Errorf("expected an unbound pre-completion verification note")
		}
		latest = line
		at, result, id, previous := note[1], note[2], note[3], note[4]
		parsed, err := time.Parse(time.RFC3339, at)
		if err != nil || timestamp(parsed) != at {
			return fmt.Errorf("invalid pre-completion verification note %s", id)
		}
		if previous == "none" {
			previous = ""
		}
		chain = append(chain, VerificationChainLink{ID: id, PreviousID: previous})

		report, ok := reports[id]
		if !ok {
			continue
		}
		if report.GeneratedAt != at || report.Result != result ||
			report.ObservedCompletionID != nil ||
			!sameVerificationID(report.PreviousVerificationID, optionalVerificationID(previous)) {
			return fmt.Errorf("verification report %s does not match the pre-completion task note", id)
		}
	}
	if latest != want {
		return fmt.Errorf("state verification tuple must match the latest unbound task note")
	}
	return ValidateVerificationChain(chain)
}

// verificationReports skips missing reports and legacy ones without an ID.
func (s *Service) verificationReports(taskID string) (map[string]VerificationArtifact, error) {
	dir := filepath.Join(s.paths.VerifyDir, taskID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read verification report directory: %w", fsCause(err))
	}
	reports := make(map[string]VerificationArtifact)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		file := filepath.Join(dir, entry.Name(), "report.json")
		// Lstat, because a dangling link is an unreadable report, not a missing one.
		if _, err := os.Lstat(file); os.IsNotExist(err) {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("read verification report %s: %w", entry.Name(), fsCause(err))
		}
		var report VerificationArtifact
		if err := json.Unmarshal(data, &report); err != nil {
			return nil, fmt.Errorf("parse verification report %s: %w", entry.Name(), err)
		}
		if report.VerificationID == "" {
			if _, id, ok := strings.Cut(entry.Name(), "-"); ok && lowerHex32.MatchString(id) {
				return nil, fmt.Errorf("verification report %s is missing its identity", entry.Name())
			}
			continue // legacy reports do not participate in identity chains.
		}
		if reports[report.VerificationID].VerificationID != "" {
			return nil, fmt.Errorf("repeated verification report id %s", report.VerificationID)
		}
		if filepath.Base(entry.Name()) == "" || filepath.Ext(entry.Name()) != "" || len(entry.Name()) < len(report.VerificationID)+1 || entry.Name()[len(entry.Name())-len(report.VerificationID)-1:] != "-"+report.VerificationID {
			return nil, fmt.Errorf("report %s is not stored in its identity-named artifact directory", report.VerificationID)
		}
		if report.TaskID != taskID {
			return nil, fmt.Errorf("verification report %s names task %q", report.VerificationID, report.TaskID)
		}
		reports[report.VerificationID] = report
	}
	return reports, nil
}

func validateTaskVerificationReports(task *Task, reports map[string]VerificationArtifact) error {
	meta := task.Frontmatter.CompletionVerificationMetadata
	if report, ok := reports[meta.LastVerificationID]; ok {
		if err := validateLatestVerificationReport(task, report); err != nil {
			return err
		}
	}
	previous := meta.LastVerificationPreviousID
	if meta.LastVerificationResult == "fail" && task.Frontmatter.Status == "completed" {
		prior, ok := reports[previous]
		if ok && prior.Result == "pass" && !sameVerificationID(prior.ObservedCompletionID, optionalVerificationID(meta.CompletionID)) {
			return fmt.Errorf("completed audit fail must directly follow the current bound pass")
		}
	}
	seen := map[string]bool{meta.LastVerificationID: true}
	for previous != "" {
		if seen[previous] {
			return fmt.Errorf("verification predecessor chain repeats id %s", previous)
		}
		seen[previous] = true
		// A missing report ends the chain: its predecessor is unknown.
		previous = valueOrEmpty(reports[previous].PreviousVerificationID)
	}
	return nil
}

func validateLatestVerificationReport(task *Task, report VerificationArtifact) error {
	meta := task.Frontmatter.CompletionVerificationMetadata
	if report.Result != meta.LastVerificationResult || report.GeneratedAt != meta.LastVerifiedAt {
		return fmt.Errorf("latest verification report does not match the task tuple")
	}
	observed := ""
	if meta.LastVerificationResult == "pass" && meta.LastVerifiedCompletionID == meta.CompletionID {
		observed = meta.LastVerifiedCompletionID
	}
	if !sameVerificationID(report.ObservedCompletionID, optionalVerificationID(observed)) {
		return fmt.Errorf("latest verification report completion binding does not match the task tuple")
	}
	if note := verificationNoteLine(meta.LastVerifiedAt, meta.LastVerificationResult, meta.LastVerificationID, meta.LastVerificationPreviousID, observed); !containsLine(task.Body, note) {
		return fmt.Errorf("latest verification task note does not match the task tuple")
	}
	if !sameVerificationID(report.PreviousVerificationID, optionalVerificationID(meta.LastVerificationPreviousID)) {
		return fmt.Errorf("latest verification report predecessor does not match the task tuple")
	}
	return nil
}

func sameVerificationID(left, right *string) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func containsLine(body, want string) bool {
	for _, line := range strings.Split(body, "\n") {
		if line == want {
			return true
		}
	}
	return false
}
