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
// wall-clock ordering. A task's persisted latest tuple must match its report,
// and available predecessor reports must form a consistent same-task chain.
func (s *Service) validateVerificationEvidence(state *State, tasks []*Task) []string {
	violations := make([]string, 0)
	for _, task := range tasks {
		if task.Frontmatter.LastVerificationID == "" {
			continue
		}
		reports, available, err := s.verificationReports(task.Frontmatter.ID)
		if err != nil {
			violations = append(violations, fmt.Sprintf("task %s verification evidence: %v", task.Frontmatter.ID, err))
			continue
		}
		if !available {
			continue // Verification artifacts are producer-local and absent in clones.
		}
		if err := validateTaskVerificationReports(task, reports); err != nil {
			violations = append(violations, fmt.Sprintf("task %s verification evidence: %v", task.Frontmatter.ID, err))
		}
	}

	fm := state.Frontmatter
	match := canonicalStateVerification.FindStringSubmatch(fm.LastVerificationResult)
	if fm.LastVerificationID == "" || match == nil {
		return violations
	}
	const tupleMismatch = "state verification tuple must match the task latest verification tuple"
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
			violations = append(violations, fmt.Sprintf("task %s verification evidence: %v", taskID, err))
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
func (s *Service) validateClearedVerification(task *Task, want string) error {
	reports, _, err := s.verificationReports(task.Frontmatter.ID)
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
		if report.TaskID != task.Frontmatter.ID || report.GeneratedAt != at || report.Result != result ||
			report.ObservedCompletionID != nil ||
			!sameVerificationID(report.PreviousVerificationID, optionalVerificationID(previous)) {
			return fmt.Errorf("verification report %s does not match the pre-completion task note", id)
		}
		delete(reports, id)
	}
	if latest != want {
		return fmt.Errorf("state verification tuple must match the latest unbound task note")
	}
	if len(reports) != 0 {
		return fmt.Errorf("verification report without a matching pre-completion task note")
	}
	return ValidateVerificationChain(chain)
}

func (s *Service) verificationReports(taskID string) (map[string]VerificationArtifact, bool, error) {
	dir := filepath.Join(s.paths.VerifyDir, taskID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("read verification report directory: %w", fsCause(err))
	}
	reports := make(map[string]VerificationArtifact)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name(), "report.json"))
		if err != nil {
			return nil, true, fmt.Errorf("read verification report %s: %w", entry.Name(), fsCause(err))
		}
		var report VerificationArtifact
		if err := json.Unmarshal(data, &report); err != nil {
			return nil, true, fmt.Errorf("parse verification report %s: %w", entry.Name(), err)
		}
		if report.VerificationID == "" {
			if _, id, ok := strings.Cut(entry.Name(), "-"); ok && lowerHex32.MatchString(id) {
				return nil, true, fmt.Errorf("verification report %s is missing its identity", entry.Name())
			}
			continue // legacy reports do not participate in identity chains.
		}
		if reports[report.VerificationID].VerificationID != "" {
			return nil, true, fmt.Errorf("repeated verification report id %s", report.VerificationID)
		}
		if filepath.Base(entry.Name()) == "" || filepath.Ext(entry.Name()) != "" || len(entry.Name()) < len(report.VerificationID)+1 || entry.Name()[len(entry.Name())-len(report.VerificationID)-1:] != "-"+report.VerificationID {
			return nil, true, fmt.Errorf("report %s is not stored in its identity-named artifact directory", report.VerificationID)
		}
		reports[report.VerificationID] = report
	}
	return reports, true, nil
}

func validateTaskVerificationReports(task *Task, reports map[string]VerificationArtifact) error {
	meta := task.Frontmatter.CompletionVerificationMetadata
	report, ok := reports[meta.LastVerificationID]
	if !ok {
		return fmt.Errorf("missing latest verification report %s", meta.LastVerificationID)
	}
	if report.TaskID != task.Frontmatter.ID || report.Result != meta.LastVerificationResult || report.GeneratedAt != meta.LastVerifiedAt {
		return fmt.Errorf("latest verification report does not match the task tuple")
	}
	observed := ""
	if meta.LastVerificationResult == "pass" && meta.LastVerifiedCompletionID == meta.CompletionID {
		observed = meta.LastVerifiedCompletionID
	}
	if !sameVerificationID(report.ObservedCompletionID, optionalVerificationID(observed)) {
		return fmt.Errorf("latest verification report completion binding does not match the task tuple")
	}
	if meta.LastVerificationResult == "fail" && task.Frontmatter.Status == "completed" && meta.LastVerificationPreviousID != "" {
		prior, ok := reports[meta.LastVerificationPreviousID]
		if ok && prior.Result == "pass" && !sameVerificationID(prior.ObservedCompletionID, optionalVerificationID(meta.CompletionID)) {
			return fmt.Errorf("completed audit fail must directly follow the current bound pass")
		}
	}
	if note := verificationNoteLine(meta.LastVerifiedAt, meta.LastVerificationResult, meta.LastVerificationID, meta.LastVerificationPreviousID, observed); !containsLine(task.Body, note) {
		return fmt.Errorf("latest verification task note does not match the task tuple")
	}
	previous := meta.LastVerificationPreviousID
	if (report.PreviousVerificationID == nil) != (previous == "") || report.PreviousVerificationID != nil && *report.PreviousVerificationID != previous {
		return fmt.Errorf("latest verification report predecessor does not match the task tuple")
	}
	seen := map[string]bool{report.VerificationID: true}
	for previous != "" {
		prior, ok := reports[previous]
		if !ok {
			// Predecessor artifacts are producer-local, so a clone may retain only
			// the latest report it has just produced.
			return nil
		}
		if prior.TaskID != task.Frontmatter.ID {
			return fmt.Errorf("predecessor %s does not identify a prior task-level verification report", previous)
		}
		if seen[prior.VerificationID] {
			return fmt.Errorf("verification predecessor chain repeats id %s", prior.VerificationID)
		}
		seen[prior.VerificationID] = true
		if prior.PreviousVerificationID == nil {
			break
		}
		previous = *prior.PreviousVerificationID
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
