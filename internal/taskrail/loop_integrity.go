package taskrail

import (
	"bytes"
	"encoding/json"
	"path"
	"reflect"
	"slices"
	"sort"
	"strings"
)

// loopIntegrityEvidence is the frozen preflight material and the post-child
// observations needed to decide whether a child stayed within its ledger grant.
// Delivery shape remains T-313's responsibility; this checker only preserves
// inputs that delivery does not authorize changing.
type loopIntegrityEvidence struct {
	Preflight          LoopPreflightSnapshot
	SelectedTask       string
	PlanningDir        string
	VerifyDir          string
	Inputs             map[string][]byte
	Git                LoopGitSnapshot
	RootRefs           map[string][]byte
	GitConfig          map[string]loopGitConfigFile
	Storage            *LoopStorageSnapshot
	Review             *LoopReviewSnapshot
	Executable         *loopChildIdentity
	ExpectedExecutable *loopChildIdentity
}

// checkLoopIntegrity reports all post-child input and ledger violations. Its
// stable ordering lets the eventual loop diagnostic remain deterministic even
// when several boundaries were changed by the same child.
func checkLoopIntegrity(evidence loopIntegrityEvidence) []MachineViolation {
	planningDir := evidence.PlanningDir
	if planningDir == "" {
		planningDir = "planning"
	}
	verifyDir := evidence.VerifyDir
	if verifyDir == "" {
		verifyDir = planningDir + "/artifacts/verify"
	}
	inputs := evidence.Preflight.Inputs()
	violations := loopIntegrityObservationViolations(evidence)

	preTasks := loopTaskInputs(inputs, planningDir)
	postTasks := loopTaskInputs(evidence.Inputs, planningDir)
	postReports := loopVerificationReports(evidence.Inputs, verifyDir)
	selectedPath := loopSelectedTaskPath(planningDir, evidence.SelectedTask)
	frozenIDs := loopFrozenVerificationIDs(inputs, planningDir, verifyDir)
	allowedArtifacts, provenFollowups := loopFreshVerificationAllowances(frozenIDs, postReports, postTasks[selectedPath], evidence.SelectedTask, verifyDir, evidence.Inputs)
	if !sameLoopFrozenState(inputs[planningDir+"/STATE.md"], evidence.Inputs[planningDir+"/STATE.md"]) {
		statePath := planningDir + "/STATE.md"
		violations = append(violations, loopIntegrityViolation("state_mutation", "frozen state fields changed during child execution", &statePath))
	}

	violations = append(violations, loopIntegrityFrozenInputViolations(inputs, evidence.Inputs, planningDir, verifyDir)...)
	violations = append(violations, loopIntegrityLedgerViolations(preTasks, postTasks, selectedPath, evidence.SelectedTask, provenFollowups)...)
	violations = append(violations, loopIntegrityVerificationViolations(inputs, evidence.Inputs, verifyDir, allowedArtifacts)...)
	violations = append(violations, loopIntegrityFreshReportViolations(frozenIDs, postReports, postTasks[selectedPath], selectedPath)...)
	violations = append(violations, loopIntegrityGitViolations(evidence)...)
	sortLoopIntegrityViolations(violations)
	return violations
}

// loopIntegrityObservationViolations checks the single-value snapshots whose
// absence means postflight could not observe the boundary at all.
func loopIntegrityObservationViolations(evidence loopIntegrityEvidence) []MachineViolation {
	violations := make([]MachineViolation, 0)
	if evidence.Storage == nil {
		violations = append(violations, loopIntegrityViolation("postflight_evidence_missing", "storage observation is required", nil))
	} else if *evidence.Storage != evidence.Preflight.Storage() {
		violations = append(violations, loopIntegrityViolation("storage_changed", "storage mode or root changed", nil))
	}
	if evidence.Review == nil {
		violations = append(violations, loopIntegrityViolation("postflight_evidence_missing", "review policy observation is required", nil))
	} else if *evidence.Review != evidence.Preflight.Review() {
		violations = append(violations, loopIntegrityViolation("review_policy_changed", "review policy changed", nil))
	}
	if evidence.ExpectedExecutable == nil || evidence.Executable == nil {
		violations = append(violations, loopIntegrityViolation("postflight_evidence_missing", "staged executable observation is required", nil))
	} else if *evidence.ExpectedExecutable != *evidence.Executable {
		violations = append(violations, loopIntegrityViolation("executable_changed", "staged executable changed", nil))
	}
	return violations
}

// loopIntegrityFrozenInputViolations also reports a child that edits a prompt
// file, because prompt files are frozen inputs.
func loopIntegrityFrozenInputViolations(inputs, post map[string][]byte, planningDir, verifyDir string) []MachineViolation {
	var violations []MachineViolation
	for inputPath, before := range inputs {
		if inputPath == planningDir+"/STATE.md" || isLoopTaskPath(inputPath, planningDir) || isLoopVerificationPath(inputPath, verifyDir) {
			continue
		}
		after, present := post[inputPath]
		if !present {
			violations = append(violations, loopIntegrityViolation("frozen_input_deleted", "frozen input was deleted", &inputPath))
		} else if !bytes.Equal(before, after) {
			violations = append(violations, loopIntegrityViolation("frozen_input_changed", "frozen input changed", &inputPath))
		}
	}
	for inputPath := range post {
		if _, present := inputs[inputPath]; present || inputPath == planningDir+"/STATE.md" || isLoopTaskPath(inputPath, planningDir) || isLoopVerificationPath(inputPath, verifyDir) {
			continue
		}
		violations = append(violations, loopIntegrityViolation("frozen_input_created", "new frozen input was created", &inputPath))
	}
	return violations
}

func loopIntegrityLedgerViolations(preTasks, postTasks map[string][]byte, selectedPath, selected string, provenFollowups map[string]bool) []MachineViolation {
	var violations []MachineViolation
	for inputPath, before := range preTasks {
		after, present := postTasks[inputPath]
		if !present {
			violations = append(violations, loopIntegrityViolation("ledger_task_deleted", "pre-existing task was deleted", &inputPath))
			continue
		}
		if inputPath == selectedPath {
			if !bytes.Equal(before, after) && !validSelectedTaskMutation(before, after) {
				violations = append(violations, loopIntegrityViolation("selected_task_mutation", "selected task changed outside canonical lifecycle fields", &inputPath))
			}
			continue
		}
		if !bytes.Equal(before, after) {
			violations = append(violations, loopIntegrityViolation("ledger_task_changed", "non-selected task changed", &inputPath))
		}
	}
	for inputPath, after := range postTasks {
		if _, present := preTasks[inputPath]; present {
			continue
		}
		if !validLoopFollowup(after, selected, provenFollowups) {
			violations = append(violations, loopIntegrityViolation("ledger_task_created", "new task is not a proven implicit follow-up", &inputPath))
		}
	}
	return violations
}

func loopIntegrityVerificationViolations(inputs, post map[string][]byte, verifyDir string, allowedArtifacts map[string]bool) []MachineViolation {
	var violations []MachineViolation
	for inputPath, before := range inputs {
		if !isLoopVerificationPath(inputPath, verifyDir) {
			continue
		}
		after, present := post[inputPath]
		if !present {
			violations = append(violations, loopIntegrityViolation("verification_artifact_deleted", "pre-existing verification artifact was deleted", &inputPath))
		} else if !bytes.Equal(before, after) {
			violations = append(violations, loopIntegrityViolation("verification_artifact_changed", "pre-existing verification artifact changed", &inputPath))
		}
	}
	for inputPath := range post {
		if _, present := inputs[inputPath]; present || !isLoopVerificationPath(inputPath, verifyDir) {
			continue
		}
		if !allowedArtifacts[inputPath] {
			violations = append(violations, loopIntegrityViolation("verification_artifact_created", "new verification artifact is not part of a fresh selected-task report", &inputPath))
		}
	}
	return violations
}

// loopIntegrityFreshReportViolations names a fresh verification whose report the
// child lost. Repository validation accepts a missing report (T-491).
func loopIntegrityFreshReportViolations(frozenIDs map[string]bool, reports map[string]VerificationArtifact, task []byte, taskPath string) []MachineViolation {
	frontmatter, _, err := parseFrontmatter[TaskFrontmatter](task)
	if err != nil || frontmatter.LastVerificationID == "" || frozenIDs[frontmatter.LastVerificationID] {
		return nil
	}
	for _, report := range reports {
		if report.VerificationID == frontmatter.LastVerificationID {
			return nil
		}
	}
	return []MachineViolation{loopIntegrityViolation("verification_report_missing", "the report of fresh verification "+frontmatter.LastVerificationID+" is missing or unreadable", &taskPath)}
}

func loopIntegrityGitViolations(evidence loopIntegrityEvidence) []MachineViolation {
	var violations []MachineViolation
	preGit := evidence.Preflight.Git()
	for ref, object := range preGit.Refs {
		if ref == preGit.Ref {
			continue
		}
		if evidence.Git.Refs[ref] != object {
			violations = append(violations, loopIntegrityViolation("git_ref_changed", "non-attached Git ref changed", &ref))
		}
	}
	for ref := range evidence.Git.Refs {
		if ref == preGit.Ref {
			continue
		}
		if _, present := preGit.Refs[ref]; !present {
			violations = append(violations, loopIntegrityViolation("git_ref_created", "new non-attached Git ref was created", &ref))
		}
	}
	preRootRefs := evidence.Preflight.RootRefs()
	for inputPath, before := range preRootRefs {
		after, present := evidence.RootRefs[inputPath]
		if !present {
			violations = append(violations, loopIntegrityViolation("root_ref_deleted", "captured Git root candidate was deleted", &inputPath))
		} else if !bytes.Equal(before, after) {
			violations = append(violations, loopIntegrityViolation("root_ref_changed", "captured Git root candidate changed", &inputPath))
		}
	}
	for inputPath := range evidence.RootRefs {
		if _, present := preRootRefs[inputPath]; !present {
			violations = append(violations, loopIntegrityViolation("root_ref_created", "new Git root candidate was created", &inputPath))
		}
	}
	return append(violations, loopIntegrityGitConfigViolations(evidence)...)
}

func loopIntegrityGitConfigViolations(evidence loopIntegrityEvidence) []MachineViolation {
	if evidence.GitConfig == nil {
		return []MachineViolation{loopIntegrityViolation("postflight_evidence_missing", "Git configuration observation is required", nil)}
	}
	var violations []MachineViolation
	preConfig := evidence.Preflight.GitConfig()
	for configPath, before := range preConfig {
		after, present := evidence.GitConfig[configPath]
		if !present || before.Present != after.Present || before.Snapshot != after.Snapshot || !bytes.Equal(before.Bytes, after.Bytes) {
			violations = append(violations, loopIntegrityViolation("git_config_changed", "repository-owned Git configuration changed", &configPath))
		}
	}
	for configPath := range evidence.GitConfig {
		if _, present := preConfig[configPath]; !present {
			violations = append(violations, loopIntegrityViolation("git_config_changed", "repository-owned Git configuration changed", &configPath))
		}
	}
	return violations
}

func sortLoopIntegrityViolations(violations []MachineViolation) {
	sort.Slice(violations, func(i, j int) bool {
		if violations[i].Code != violations[j].Code {
			return violations[i].Code < violations[j].Code
		}
		if violations[i].Path == nil || violations[j].Path == nil {
			if violations[i].Path == nil && violations[j].Path == nil {
				return violations[i].Message < violations[j].Message
			}
			return violations[i].Path != nil
		}
		if *violations[i].Path != *violations[j].Path {
			return *violations[i].Path < *violations[j].Path
		}
		return violations[i].Message < violations[j].Message
	})
}

func sameLoopFrozenState(before, after []byte) bool {
	left, _, leftErr := parseFrontmatter[StateFrontmatter](before)
	right, _, rightErr := parseFrontmatter[StateFrontmatter](after)
	return leftErr == nil && rightErr == nil && left.SchemaVersion == right.SchemaVersion && left.ActiveSpecVersion == right.ActiveSpecVersion && left.ActiveSpecPath == right.ActiveSpecPath && reflect.DeepEqual(left.ContinuationNotes, right.ContinuationNotes)
}

func loopIntegrityViolation(code, message string, inputPath *string) MachineViolation {
	if inputPath == nil {
		return MachineViolation{Code: code, Message: message}
	}
	value := *inputPath
	return MachineViolation{Code: code, Message: message, Path: &value}
}

func loopTaskInputs(inputs map[string][]byte, planningDir string) map[string][]byte {
	tasks := make(map[string][]byte)
	for inputPath, data := range inputs {
		if isLoopTaskPath(inputPath, planningDir) {
			tasks[inputPath] = data
		}
	}
	return tasks
}

func isLoopTaskPath(inputPath, planningDir string) bool {
	return strings.HasPrefix(inputPath, planningDir+"/tasks/") && path.Ext(inputPath) == ".md" && path.Dir(strings.TrimPrefix(inputPath, planningDir+"/tasks/")) == "."
}

func loopSelectedTaskPath(planningDir, taskID string) string {
	return planningDir + "/tasks/" + taskID + ".md"
}

func validSelectedTaskMutation(before, after []byte) bool {
	final, body, err := parseFrontmatter[TaskFrontmatter](after)
	if err != nil {
		return false
	}
	original, originalBody, err := parseFrontmatter[TaskFrontmatter](before)
	if err != nil || loopTaskContractBody(originalBody) != loopTaskContractBody(body) {
		return false
	}
	expected, err := patchLifecycleTaskBytes(before, &Task{Frontmatter: final, Body: body}, map[string]string{
		"status":     final.Status,
		"updated_at": "\"" + final.UpdatedAt + "\"",
	})
	return err == nil && lifecycleMetadataWritten(expected, after, original, final)
}

// lifecycleMetadataWritten reports whether complete and verify can turn current
// into the exact final bytes. The writers append a missing field and keep a
// present one in place, so field order depends on the commands that ran (T-488).
// Two verifications give every order: a later one only rewrites fields in place
// or moves the completion binding to a position that the second can also give.
// Values that contradict each other are left to validation and
// loopLifecycleCandidate.
func lifecycleMetadataWritten(current, after []byte, original, final TaskFrontmatter) bool {
	var err error
	completed := final.CompletionID != original.CompletionID
	if completed {
		if current, err = patchCompletionMetadata(current, &Task{Frontmatter: final}); err != nil {
			return false
		}
	}
	if final.LastVerificationID == "" || final.LastVerificationID == original.LastVerificationID {
		return bytes.Equal(current, after)
	}
	first := completed || original.LastVerificationID == ""
	repeated := final.LastVerificationPreviousID != ""
	if !first && !repeated {
		return false
	}
	starts := [][]byte{current}
	if first && repeated {
		starts = nil
		// The first verification may have failed or passed.
		for _, bound := range []string{"", final.CompletionID} {
			step := final
			step.LastVerificationPreviousID, step.LastVerifiedCompletionID = "", bound
			verified, err := patchVerificationMetadata(current, &Task{Frontmatter: step})
			if err != nil {
				return false
			}
			starts = append(starts, verified)
		}
	}
	for _, start := range starts {
		if verified, err := patchVerificationMetadata(start, &Task{Frontmatter: final}); err == nil && bytes.Equal(verified, after) {
			return true
		}
	}
	return false
}

// Only a terminal Implementation Notes section may grow during lifecycle writes.
func loopTaskContractBody(body string) string {
	lines := strings.Split(body, "\n")
	safeLines := markdownLinesWithoutFencedContent(body)
	boundary, offset := len(body), 0
	for i, line := range safeLines {
		level, heading := markdownATXHeading(line)
		if i > 0 && markdownSetextTextCandidate(safeLines[i-1]) && (markdownSetextH1Underline(line) || markdownSetextH2Underline(line)) {
			boundary = len(body)
		}
		if level == 1 || level == 2 {
			boundary = len(body)
			if level == 2 && heading == "Implementation Notes" {
				boundary = offset
			}
		}
		offset += len(lines[i]) + 1
	}
	return strings.TrimRight(body[:boundary], "\n")
}

func validLoopFollowup(data []byte, selected string, proven map[string]bool) bool {
	frontmatter, _, err := parseFrontmatter[TaskFrontmatter](data)
	policyPresent, reasonPresent := loopPolicyPresence(frontmatter.LoopPolicyMetadata)
	if err != nil || frontmatter.Status != "todo" || !proven[frontmatter.ID] || policyPresent || reasonPresent {
		return false
	}
	for _, dependency := range frontmatter.Dependencies {
		if dependency == selected {
			return true
		}
	}
	return false
}

func isLoopVerificationPath(inputPath, verifyDir string) bool {
	return strings.HasPrefix(inputPath, verifyDir+"/")
}

func loopVerificationReports(inputs map[string][]byte, verifyDir string) map[string]VerificationArtifact {
	reports := make(map[string]VerificationArtifact)
	for inputPath, data := range inputs {
		if !strings.HasPrefix(inputPath, verifyDir+"/") || path.Base(inputPath) != "report.json" {
			continue
		}
		var report VerificationArtifact
		if json.Unmarshal(data, &report) == nil && report.VerificationID != "" {
			reports[inputPath] = report
		}
	}
	return reports
}

func loopFrozenVerificationIDs(inputs map[string][]byte, planningDir, verifyDir string) map[string]bool {
	ids := make(map[string]bool)
	for _, report := range loopVerificationReports(inputs, verifyDir) {
		ids[report.VerificationID] = true
	}
	for inputPath, data := range inputs {
		if isLoopTaskPath(inputPath, planningDir) {
			frontmatter, _, err := parseFrontmatter[TaskFrontmatter](data)
			if err == nil {
				ids[frontmatter.LastVerificationID] = frontmatter.LastVerificationID != ""
				ids[frontmatter.LastVerificationPreviousID] = frontmatter.LastVerificationPreviousID != ""
			}
		}
	}
	if state, _, err := parseFrontmatter[StateFrontmatter](inputs[planningDir+"/STATE.md"]); err == nil {
		ids[state.LastVerificationID] = state.LastVerificationID != ""
		ids[state.LastVerificationPreviousID] = state.LastVerificationPreviousID != ""
	}
	for inputPath := range inputs {
		if !isLoopVerificationPath(inputPath, verifyDir) {
			continue
		}
		name := path.Base(path.Dir(inputPath))
		if dash := strings.LastIndex(name, "-"); dash >= 0 && lowerHex32.MatchString(name[dash+1:]) {
			ids[name[dash+1:]] = true
		}
	}
	return ids
}

func loopFreshVerificationAllowances(preIDs map[string]bool, post map[string]VerificationArtifact, selectedTask []byte, selected, verifyDir string, inputs map[string][]byte) (map[string]bool, map[string]bool) {
	artifacts := make(map[string]bool)
	followups := make(map[string]bool)
	fresh := make(map[string]VerificationArtifact)
	paths := make(map[string]string)
	duplicates := make(map[string]bool)
	for reportPath, report := range post {
		if preIDs[report.VerificationID] || report.TaskID != selected || !lowerHex32.MatchString(report.VerificationID) {
			continue
		}
		dir := path.Dir(reportPath)
		if !strings.HasSuffix(path.Base(dir), "-"+report.VerificationID) || path.Dir(dir) != verifyDir+"/"+selected {
			continue
		}
		if _, present := fresh[report.VerificationID]; present {
			duplicates[report.VerificationID] = true
			continue
		}
		fresh[report.VerificationID] = report
		paths[report.VerificationID] = dir
	}
	frontmatter, body, err := parseFrontmatter[TaskFrontmatter](selectedTask)
	if err != nil {
		return artifacts, followups
	}
	allow := func(id string) bool {
		report, present := fresh[id]
		if !present || duplicates[id] {
			return false
		}
		names := []string{"plan.md", "report.json", "report.md"}
		for _, name := range names {
			if _, present := inputs[path.Join(paths[id], name)]; !present {
				return false
			}
		}
		for _, name := range names {
			artifacts[path.Join(paths[id], name)] = true
		}
		if report.FollowupTaskID != "" {
			followups[report.FollowupTaskID] = true
		}
		return true
	}
	seen := make(map[string]bool)
	// follow allows the chain that ends at id. It returns the chain's first report
	// if every link up to it is fresh, and false for a cycle.
	follow := func(id string) (string, bool) {
		for id != "" {
			if seen[id] {
				return "", false
			}
			seen[id] = true
			if !allow(id) {
				return "", true
			}
			if fresh[id].PreviousVerificationID == nil {
				return id, true
			}
			id = *fresh[id].PreviousVerificationID
		}
		return "", true
	}
	first, ok := follow(frontmatter.LastVerificationID)
	if ok && frontmatter.CompletionID != "" && (first != "" || frontmatter.LastVerificationID == "") {
		_, ok = follow(loopReportBeforeCompletion(body, fresh, first))
	}
	if !ok {
		return make(map[string]bool), make(map[string]bool)
	}
	return artifacts, followups
}

// loopReportBeforeCompletion returns the last verification that a child recorded
// before it completed the task. Completion clears the verification tuple, and
// first, the first verification after it, names no predecessor, so only the task
// notes still connect that earlier chain to the task (T-488).
func loopReportBeforeCompletion(body string, fresh map[string]VerificationArtifact, first string) string {
	note := func(id string) string {
		report := fresh[id]
		return verificationNoteLine(report.GeneratedAt, report.Result, id, valueOrEmpty(report.PreviousVerificationID), valueOrEmpty(report.ObservedCompletionID))
	}
	// Raw lines, because an open fence in an earlier note hides later notes from
	// Markdown. The body outside the notes is frozen.
	lines := strings.Split(body, "\n")
	if first != "" {
		lines = lines[:max(slices.Index(lines, note(first)), 0)]
	}
	for i, line := range slices.Backward(lines) {
		// A repeated line is a quotation in a later note, not a record.
		if match := unboundVerificationNote.FindStringSubmatch(line); match != nil && slices.Index(lines, line) == i {
			if line == note(match[3]) {
				return match[3]
			}
			return ""
		}
	}
	return ""
}
