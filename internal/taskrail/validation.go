package taskrail

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

func (s *Service) Validate() (ValidationResult, error) {
	result, err := s.validateFiles()
	if err != nil {
		return result, err
	}
	return s.withIgnoredMarker(result), nil
}

// validatePlan is the verdict for commands that need a valid plan, without what only
// Validate and the loop refuse: a marker that Git ignores, and links (T-602).
func (s *Service) validatePlan() (ValidationResult, error) {
	result, err := s.validateFiles()
	return result.withoutTxFindings(), err
}

// withoutTxFindings drops what the transaction of a writer refuses with its own error.
func (r ValidationResult) withoutTxFindings() ValidationResult {
	kept := slices.DeleteFunc(slices.Clone(r.Violations), func(violation MachineViolation) bool { return violation.leftToTx })
	return ValidationResult{Valid: r.Valid || len(r.Violations) != 0 && len(kept) == 0, Violations: kept}
}

func (s *Service) validateFiles() (ValidationResult, error) {
	if err := s.paths.ensureStorageCapability(); err != nil {
		return ValidationResult{}, err
	}
	state, stateErr := s.loadState()
	tasks, taskErr := s.loadTasks()
	if stateErr == nil && taskErr == nil {
		return s.validateInMemory(state, tasks), nil
	}
	violations := s.layoutViolations()
	if stateErr != nil {
		violations = append(violations, newViolation(MachineFailureFor(stateErr).Code, s.reportedStatePath(), "%v", stateErr))
	}
	if taskErr != nil {
		violation := errorViolation(taskErr)
		if len(MachineFailureFor(taskErr).Paths) != 0 {
			violation.Code = violationTaskUnreadable
		}
		violations = append(violations, violation)
	}
	return ValidationResult{Violations: violations}, nil
}

// layoutViolations reports the on-disk structural checks, split out of Validate
// so a caller holding state and tasks in memory can run the same rules without
// re-reading them (validateInMemory).
func (s *Service) layoutViolations() Violations {
	violations := make(Violations, 0)
	// Artifacts (ArtifactsDir/VerifyDir) are gitignored output and empty on a
	// clean checkout, so they are not required; verify creates them on demand.
	for _, requiredDir := range []string{s.paths.SpecsDir, s.paths.PlanningDir} {
		if !dirExists(requiredDir) {
			logical := s.paths.logicalManagedPath(requiredDir)
			violations = append(violations, newViolation(MachineCodeNotInitialized, logical, "missing required directory %s", logical))
		}
	}
	for _, requiredFile := range []string{filepath.Join(s.paths.SpecsDir, "README.md"), s.paths.StateFile} {
		if !fileExists(requiredFile) {
			logical := s.paths.logicalManagedPath(requiredFile)
			violations = append(violations, newViolation(MachineCodeNotInitialized, logical, "missing required file %s", logical))
		}
	}
	legacyPolicy := filepath.Join(s.paths.PlanningDir, "AUTONOMY.tsv")
	logicalPolicy := s.paths.logicalManagedPath(legacyPolicy)
	if _, err := os.Lstat(legacyPolicy); err == nil {
		violations = append(violations, newViolation(MachineCodeUnsupported, logicalPolicy, "unsupported legacy input %s: record any intended decisions and reasons, remove the entry manually, complete any required layout upgrade, then use taskrail task loop allow|hold <task-id> --reason <reason>; tasks without explicit policy remain implicit hold", logicalPolicy))
	} else if !errors.Is(err, os.ErrNotExist) {
		violations = append(violations, newViolation(MachineCodeUnsupported, logicalPolicy, "inspect unsupported legacy input %s: %v", logicalPolicy, fsCause(err)))
	}
	return violations
}

// validateInMemory applies the rules of validatePlan to the state and tasks the caller
// supplies instead of what is on disk, so that a writer and its dry run report what
// Validate will say about their candidate (T-556); withIgnoredMarker completes that
// report. Rules that read other files (spec anchors, verification reports) still hit
// the real disk, so only the caller's pending edit is hypothetical.
func (s *Service) validateInMemory(state *State, tasks []*Task) ValidationResult {
	violations := s.layoutViolations()
	violations = append(violations, s.validateState(state)...)
	violations = append(violations, s.validateTasks(state, tasks)...)
	violations = append(violations, s.validateVerificationEvidence(state, tasks)...)
	if s.paths.LayoutVersion >= layout2Version { // Layout 1 has no writers, and v0.4.0 reads it.
		for _, violation := range s.unwritablePlanFiles(tasks) {
			if violation.Path == nil || *violation.Path != state.Frontmatter.ActiveSpecPath { // validateState has it
				violations = append(violations, violation)
			}
		}
	}
	return ValidationResult{Valid: len(violations) == 0, Violations: violations}
}

// writtenValidation is the verdict to report for an accepted candidate. It judges
// STATE.md as marshalState writes it, which corrects an old layout; a writer decides
// by the uncorrected state, or it would accept what it refuses today (T-556).
func (s *Service) writtenValidation(state *State, tasks []*Task, accepted ValidationResult) ValidationResult {
	if !slices.ContainsFunc(accepted.Violations, func(violation MachineViolation) bool {
		return violation.Code == MachineCodeIncompatibleLayout
	}) {
		return accepted
	}
	return s.validateInMemory(stateAtSchema(s.stateSchemaVersion(), state), tasks)
}

func (s *Service) validateState(state *State) Violations {
	violations := make(Violations, 0)
	statePath := s.reportedStatePath()
	report := func(code, message string) {
		violations = append(violations, newViolation(code, statePath, "%s", message))
	}
	expectedSchema := s.stateSchemaVersion()
	if state.Frontmatter.SchemaVersion != expectedSchema {
		report(MachineCodeIncompatibleLayout, fmt.Sprintf("state schema_version must be %d", expectedSchema))
	}
	if expectedSchema >= stateSchemaVersionLayout2 {
		// Reject reintroduced prose rather than letting a later writer silently
		// erase it (specs/v0.5.0.md#layout-compatibility-and-upgrade).
		if state.Frontmatter.ContinuationNotes != nil {
			report(MachineCodeIncompatibleLayout, "state schema 2 must not carry continuation_notes")
		}
		if hasMarkdownHeading(state.Body, "Notes") {
			report(MachineCodeIncompatibleLayout, "state schema 2 must not render a Notes section")
		}
	}
	if strings.TrimSpace(state.Frontmatter.ActiveSpecPath) == "" {
		report(MachineCodeRepositoryInvalid, "state active_spec_path must not be empty")
	} else if err := s.validateActiveSpecCoherence(state); err != nil {
		report(MachineCodeRepositoryInvalid, err.Error())
	}
	if strings.TrimSpace(state.Frontmatter.StatusSummary) == "" {
		report(MachineCodeRepositoryInvalid, "state status_summary must not be empty")
	}
	violations = append(violations, violationsAt(MachineCodeRepositoryInvalid, statePath, validateStateVerificationFields(state.Frontmatter))...)
	violations = append(violations, violationsAt(violationArtifactReference, statePath, stateArtifactRefsForPrefix(state.Frontmatter, s.logicalArtifactPrefix()))...)
	return violations
}

func validateStateVerificationFields(fm StateFrontmatter) []string {
	violations := make([]string, 0)
	if fm.LastVerificationID == "" {
		if fm.LastVerificationPreviousID != "" || fm.LastVerifiedCompletionID != "" {
			violations = append(violations, "state verification predecessor and completion binding require last_verification_id")
		}
		return violations
	}
	if !lowerHex32.MatchString(fm.LastVerificationID) {
		violations = append(violations, "state last_verification_id must be lower-case 32-hex")
	}
	match := canonicalStateVerification.FindStringSubmatch(fm.LastVerificationResult)
	if match == nil || match[4] != fm.LastVerificationID {
		violations = append(violations, "state last_verification_result must be canonical and match last_verification_id")
	}
	if previous := fm.LastVerificationPreviousID; previous != "" && (!lowerHex32.MatchString(previous) || previous == fm.LastVerificationID) {
		violations = append(violations, "state last_verification_previous_id must be a distinct lower-case 32-hex")
	}
	if completion := fm.LastVerifiedCompletionID; completion != "" && (!lowerHex32.MatchString(completion) || match == nil || match[1] != "pass") {
		violations = append(violations, "state last_verified_completion_id requires a passing verification and lower-case 32-hex")
	}
	return violations
}

// validateActiveSpecCoherence rejects aliases and mismatched state fields before
// a reader can report against a spec other than the version state declares.
func (s *Service) validateActiveSpecCoherence(state *State) error {
	version := state.Frontmatter.ActiveSpecVersion
	if !specVersionPattern.MatchString(version) {
		return fmt.Errorf("state active_spec_version %q is not a discoverable versioned spec", version)
	}
	expected := path.Join(s.paths.LogicalSpecsDir, version+".md")
	if state.Frontmatter.ActiveSpecPath != expected {
		return fmt.Errorf("state active_spec_path does not exist or is not canonical: %q must be %q for active_spec_version %s", state.Frontmatter.ActiveSpecPath, expected, version)
	}
	physical, err := s.paths.physicalSpecPath(expected)
	if err != nil {
		return fmt.Errorf("state active_spec_path does not exist: %s", state.Frontmatter.ActiveSpecPath)
	}
	actual, found, err := exactChild(s.paths.SpecsDir, version+".md")
	if err != nil || !found || actual != physical {
		return fmt.Errorf("state active_spec_path does not exist: %s", state.Frontmatter.ActiveSpecPath)
	}
	if err := validateRegularFile(s.paths.RepoRoot, physical); err != nil {
		return fmt.Errorf("state active_spec_path is unsafe: %v", explainPlanLink(s.paths.RepoRoot, physical, err))
	}
	return nil
}

// gitignoredArtifactPrefix is the repo-relative prefix of the gitignored
// planning/artifacts/ tree. A clean checkout drops that tree, so a committed
// reference to a concrete file under it always dangles. We pattern-match the
// prefix rather than shelling out to git (T-026).
const gitignoredArtifactPrefix = "planning/artifacts/"

func (s *Service) logicalArtifactPrefix() string {
	return path.Join(s.paths.LogicalPlanningDir, "artifacts") + "/"
}

// danglingArtifactPaths returns concrete file paths under the gitignored
// artifacts tree referenced in s. It targets producer-only pointers like
// planning/artifacts/verify/T-011/<ts>/report.json (the rot scrubbed in
// T-021/T-022/T-023), not the contract prose the scrub deliberately kept:
// bare directory prefixes (planning/artifacts/verify/) and placeholder paths
// (planning/artifacts/manual-test/T-019/<timestamp>/) are legitimate and pass.
// It scans for the prefix as a plain substring anywhere in s; committed
// planning prose does not embed the prefix inside unrelated tokens (e.g. URLs),
// so keeping the scan simple is preferred over anchoring to word boundaries.
func danglingArtifactPaths(s string) []string {
	return danglingArtifactPathsForPrefix(s, gitignoredArtifactPrefix)
}

func danglingArtifactPathsForPrefix(s, prefix string) []string {
	paths := make([]string, 0)
	for rest := s; ; {
		idx := strings.Index(rest, prefix)
		if idx < 0 {
			break
		}
		end := idx
		for end < len(rest) && isArtifactPathByte(rest[end]) {
			end++
		}
		token := rest[idx:end]
		rest = rest[end:]
		if isConcreteArtifactFile(token) {
			paths = append(paths, token)
		}
	}
	return paths
}

func isArtifactPathByte(b byte) bool {
	switch {
	case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9':
		return true
	case b == '/' || b == '.' || b == '-' || b == '_' || b == '<' || b == '>':
		return true
	default:
		return false
	}
}

// isConcreteArtifactFile reports whether token names a specific file (not a
// directory or placeholder) inside the artifacts tree. Placeholder markers and
// bare directory references are treated as contract prose and ignored.
func isConcreteArtifactFile(token string) bool {
	if strings.ContainsAny(token, "<>") || strings.Contains(token, "...") {
		return false
	}
	base := path.Base(token)
	dot := strings.LastIndex(base, ".")
	if dot <= 0 || dot == len(base)-1 {
		return false
	}
	ext := base[dot+1:]
	// Artifact files use short extensions (report.json, report.md, .txt, .log).
	// Cap the extension length so a directory segment that merely contains a dot
	// (e.g. a versioned dir) is not mistaken for a file. Longer extensions are
	// out of scope: no producer writes them, and prose stays unflagged.
	if len(ext) > 6 {
		return false
	}
	for i := 0; i < len(ext); i++ {
		b := ext[i]
		if (b < 'a' || b > 'z') && (b < 'A' || b > 'Z') && (b < '0' || b > '9') {
			return false
		}
	}
	return true
}

// stateArtifactRefsForPrefix flags committed STATE.md frontmatter fields that
// point at a concrete gitignored artifact file, naming the offending field.
func stateArtifactRefsForPrefix(fm StateFrontmatter, prefix string) []string {
	violations := make([]string, 0)
	scan := func(field, value string) {
		for _, p := range danglingArtifactPathsForPrefix(value, prefix) {
			violations = append(violations, fmt.Sprintf("state %s references gitignored artifact path %s", field, p))
		}
	}
	scan("last_verification_result", fm.LastVerificationResult)
	scan("last_verification_id", fm.LastVerificationID)
	scan("last_verification_previous_id", fm.LastVerificationPreviousID)
	scan("next_action", fm.NextAction)
	scan("current_task_title", fm.CurrentTaskTitle)
	for _, v := range fm.RelevantArtifacts {
		scan("relevant_artifacts", v)
	}
	for _, v := range fm.ContinuationNotes {
		scan("continuation_notes", v)
	}
	for _, v := range fm.Blockers {
		scan("blockers", v)
	}
	return violations
}

// taskArtifactRefsForPrefix flags a committed task file (frontmatter title and
// body lines) that points at a concrete gitignored artifact file.
func taskArtifactRefsForPrefix(task *Task, prefix string) []string {
	violations := make([]string, 0)
	id := task.Frontmatter.ID
	for _, p := range danglingArtifactPathsForPrefix(task.Frontmatter.Title, prefix) {
		violations = append(violations, fmt.Sprintf("task %s title references gitignored artifact path %s", id, p))
	}
	// An artifact path never spans a newline (\n is not a path byte), so a
	// single whole-body scan yields the same tokens as a per-line scan.
	for _, p := range danglingArtifactPathsForPrefix(task.Body, prefix) {
		violations = append(violations, fmt.Sprintf("task %s body references gitignored artifact path %s", id, p))
	}
	return violations
}

// detectDependencyCycles reports directed cycles among existing task
// dependencies. Missing deps and self-deps are reported by validateTasks, so
// only edges between distinct existing tasks are followed here. Each distinct
// cycle is reported once regardless of traversal entry point.
func detectDependencyCycles(tasks []*Task) []string {
	exists := make(map[string]struct{}, len(tasks))
	for _, task := range tasks {
		exists[task.Frontmatter.ID] = struct{}{}
	}
	adj := make(map[string][]string, len(tasks))
	for _, task := range tasks {
		id := task.Frontmatter.ID
		for _, dep := range task.Frontmatter.Dependencies {
			if dep == id {
				continue // self-dependency handled by validateTasks
			}
			if _, ok := exists[dep]; ok {
				adj[id] = append(adj[id], dep)
			}
		}
	}

	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := make(map[string]int, len(tasks))
	reported := make(map[string]struct{})
	violations := make([]string, 0)
	stack := make([]string, 0, len(tasks))

	// Recursion depth is bounded by the longest dependency chain; planning
	// backlogs are small, so an explicit work stack is not warranted.
	var visit func(id string)
	visit = func(id string) {
		color[id] = gray
		stack = append(stack, id)
		for _, dep := range adj[id] {
			switch color[dep] {
			case gray:
				cycle := append(append([]string{}, stack[slices.Index(stack, dep):]...), dep)
				sig := cycleSignature(cycle)
				if _, seen := reported[sig]; !seen {
					reported[sig] = struct{}{}
					violations = append(violations, "dependency cycle detected: "+strings.Join(cycle, " -> "))
				}
			case white:
				visit(dep)
			}
		}
		stack = stack[:len(stack)-1]
		color[id] = black
	}

	for _, task := range tasks {
		if color[task.Frontmatter.ID] == white {
			visit(task.Frontmatter.ID)
		}
	}
	return violations
}

// cycleSignature normalizes a directed cycle (given as [a, b, ..., a]) to a
// rotation starting at its smallest node so the same cycle discovered from
// different entry points yields one signature.
func cycleSignature(cycle []string) string {
	nodes := cycle[:len(cycle)-1] // drop the repeated closing node
	minIdx := 0
	for i, n := range nodes {
		if n < nodes[minIdx] {
			minIdx = i
		}
	}
	rotated := append(append([]string{}, nodes[minIdx:]...), nodes[:minIdx]...)
	return strings.Join(rotated, ">")
}

func (s *Service) validateTasks(state *State, tasks []*Task) Violations {
	violations := make(Violations, 0)
	seen := make(map[string]struct{}, len(tasks))
	// seenPrefix maps a numeric prefix to the first id that claimed it, so two
	// distinct ids sharing a `^T-(\d+)` prefix (e.g. T-001 and
	// T-001-milestone-v0.1.0) are reported as a collision even though exact-string
	// dedup treats them as different tasks.
	seenPrefix := make(map[int]string, len(tasks))
	// canonical drops duplicate-id files (each id's first occurrence wins), so the
	// current_task/in_progress reconciliation below counts a duplicated id once,
	// matching the shared inProgressTasks contract repair also relies on.
	canonical := make([]*Task, 0, len(tasks))
	for _, task := range tasks {
		if _, ok := seen[task.Frontmatter.ID]; ok {
			violations = append(violations, newViolation(violationTaskIDConflict, s.violationTaskPath(task), "duplicate task id %s", task.Frontmatter.ID))
			continue
		}
		seen[task.Frontmatter.ID] = struct{}{}
		canonical = append(canonical, task)

		if prefix, ok := taskNumericPrefix(task.Frontmatter.ID); ok {
			if firstID, collides := seenPrefix[prefix]; collides {
				violations = append(violations, newViolation(violationTaskIDConflict, s.violationTaskPath(task), "tasks %s and %s share numeric id prefix T-%03d", firstID, task.Frontmatter.ID, prefix))
			} else {
				seenPrefix[prefix] = task.Frontmatter.ID
			}
		}

		violations = append(violations, s.validateTaskFields(task)...)
	}

	for _, task := range tasks {
		for _, dep := range task.Frontmatter.Dependencies {
			if _, ok := seen[dep]; !ok {
				violations = append(violations, newViolation(MachineCodeTaskNotFound, s.violationTaskPath(task), "task %s depends on missing task %s", task.Frontmatter.ID, dep))
			}
		}
	}

	violations = append(violations, violationsAt(MachineCodeDependencyCycle, "", detectDependencyCycles(tasks))...)

	inProgress := inProgressTasks(canonical)
	if len(inProgress) > 1 {
		ids := make([]string, 0, len(inProgress))
		for _, task := range inProgress {
			ids = append(ids, task.Frontmatter.ID)
		}
		violations = append(violations, newViolation(MachineCodeInvalidStatus, "", "multiple in_progress tasks: %s", strings.Join(ids, ", ")))
	}
	if violation := validateCurrentTaskBinding(state.Frontmatter.CurrentTask, inProgress); violation != "" {
		violations = append(violations, newViolation(violationStateDrift, s.reportedStatePath(), "%s", violation))
	}

	return violations
}

// validateTaskFields reports the rules that judge one task file on its own,
// independent of the other tasks.
func (s *Service) validateTaskFields(task *Task) Violations {
	violations := make(Violations, 0)
	id, taskPath := task.Frontmatter.ID, s.violationTaskPath(task)
	report := func(code, format string, args ...any) {
		violations = append(violations, newViolation(code, taskPath, format, args...))
	}
	if id == "" {
		report(MachineCodeRepositoryInvalid, "task file %s missing id", taskPath)
	}
	if base := filepath.Base(task.Filename); base != id+".md" {
		report(MachineCodeRepositoryInvalid, "task %s filename must be %s.md", id, id)
	}
	if _, ok := validStatuses[task.Frontmatter.Status]; !ok {
		report(MachineCodeInvalidStatus, "task %s has invalid status %q", id, task.Frontmatter.Status)
	}
	if _, ok := validPriorites[task.Frontmatter.Priority]; !ok {
		report(MachineCodeRepositoryInvalid, "task %s has invalid priority %q", id, task.Frontmatter.Priority)
	}
	for _, violation := range ValidateCompletionVerificationMetadata(task.Frontmatter.Status, task.Frontmatter.CompletionVerificationMetadata) {
		report(MachineCodeRepositoryInvalid, "task %s lifecycle metadata: %s", id, violation)
	}
	for _, violation := range ValidateLoopPolicyMetadata(task.Frontmatter.LoopPolicyMetadata) {
		report(MachineCodePolicyInvalid, "task %s loop policy: %s", id, violation)
	}
	for _, field := range loopPolicyFieldsInBody(task.Body) {
		report(MachineCodePolicyInvalid, "task %s has %s outside frontmatter", id, field)
	}
	for _, dep := range task.Frontmatter.Dependencies {
		if dep == id {
			report(MachineCodeDependencyCycle, "task %s cannot depend on itself", id)
		}
	}
	if strings.TrimSpace(task.Frontmatter.SpecRef) == "" {
		report(violationSpecRefInvalid, "task %s missing spec_ref", id)
	} else if _, err := s.validateSpecRef(task.Frontmatter.SpecRef); err != nil {
		report(violationSpecRefInvalid, "task %s invalid spec_ref: %v", id, err)
	}
	violations = append(violations, violationsAt(violationArtifactReference, taskPath, taskArtifactRefsForPrefix(task, s.logicalArtifactPrefix()))...)
	return violations
}

// violationTaskPath is empty for a task that was never read from a file.
func (s *Service) violationTaskPath(task *Task) string {
	if task.Path != "" || task.Filename == "" {
		return task.Path
	}
	return s.paths.logicalManagedPath(task.Filename)
}

func validateCurrentTaskBinding(currentTask string, inProgress []*Task) string {
	if len(inProgress) == 1 {
		if currentTask != inProgress[0].Frontmatter.ID {
			return fmt.Sprintf("state current_task %q does not match in_progress task %q", currentTask, inProgress[0].Frontmatter.ID)
		}
		return ""
	}
	if currentTask != "" {
		return fmt.Sprintf("state current_task %q set but no task is in_progress", currentTask)
	}
	return ""
}

// parseSpecRef splits a `path#anchor` spec reference into its structural parts
// without touching the filesystem. It is the shared shape check for both a real
// task's spec_ref (validateSpecRef adds the file/heading existence check) and an
// import draft's spec_ref (validated structurally only, before the spec exists).
func parseSpecRef(specRef string) (string, string, error) {
	parts := strings.SplitN(specRef, "#", 2)
	if len(parts) != 2 {
		return "", "", errors.New("spec_ref must include a path and heading anchor")
	}
	if strings.TrimSpace(parts[0]) == "" {
		return "", "", errors.New("spec_ref path must not be empty")
	}
	pathPart := filepath.Clean(parts[0])
	if pathPart == ".." || strings.HasPrefix(pathPart, ".."+string(filepath.Separator)) {
		return "", "", errors.New("spec_ref path must stay within the repository")
	}
	anchor := strings.TrimSpace(parts[1])
	if anchor == "" {
		return "", "", errors.New("spec_ref anchor must not be empty")
	}
	return pathPart, anchor, nil
}

// normalizeSpecRef returns the canonical stored form of a spec_ref: the path half
// cleaned and slash-separated, the anchor half verbatim. Writers persist this form
// so one reference has exactly one spelling on disk, which is what makes `task
// repoint`'s literal no-op comparison correct. It normalizes through parseSpecRef,
// so it never widens what is accepted — the traversal and shape guards still run.
func normalizeSpecRef(specRef string) (string, error) {
	pathPart, _, err := parseSpecRef(specRef)
	if err != nil {
		return "", err
	}
	// parseSpecRef trims its anchor for lookup; the stored form keeps the
	// operator's spelling, so re-take the raw half rather than the trimmed one.
	_, rawAnchor, _ := strings.Cut(specRef, "#")
	return filepath.ToSlash(pathPart) + "#" + rawAnchor, nil
}

// validateSpecRef resolves a spec_ref against the working tree and returns its
// canonical stored form. Returning the normalized value (rather than only an
// error) is what keeps writers from persisting a non-canonical spelling: every
// write path already has to call this, so the canonical form is what it has in
// hand. Read-only callers discard it.
func (s *Service) validateSpecRef(specRef string) (string, error) {
	pathPart, anchor, err := parseSpecRef(specRef)
	if err != nil {
		return "", err
	}

	fullPath, err := s.paths.physicalSpecPath(filepath.ToSlash(pathPart))
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return "", fmt.Errorf("read spec file %s: %w", pathPart, fsCause(err))
	}
	anchors := collectHeadingAnchors(string(data))
	if _, ok := anchors[anchor]; !ok {
		return "", fmt.Errorf("heading #%s not found in %s", anchor, pathPart)
	}
	return normalizeSpecRef(specRef)
}

// collectHeadingAnchors is the set view of a spec's spec_ref anchors, used by
// validateSpecRef to accept or reject a task's heading anchor. It is derived from
// collectHeadingAnchorList so the anchors `spec show --anchors` lists are exactly
// the anchors validation accepts — one slug rule, no re-implementation.
func collectHeadingAnchors(markdown string) map[string]struct{} {
	list := collectHeadingAnchorList(markdown)
	anchors := make(map[string]struct{}, len(list))
	for _, a := range list {
		anchors[a.Anchor] = struct{}{}
	}
	return anchors
}

// collectHeadingAnchorList returns a spec's spec_ref anchors in document order,
// deduped by slug (first occurrence wins). Empty slugs (headings that are pure
// punctuation) are skipped: parseSpecRef already rejects an empty anchor, so they
// are never a valid spec_ref and would only add noise to the listing.
func collectHeadingAnchorList(markdown string) []SpecAnchor {
	var list []SpecAnchor
	seen := make(map[string]struct{})
	for _, line := range markdownLinesWithoutFencedContent(markdown) {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "#") {
			continue
		}
		afterHashes := strings.TrimLeft(trimmed, "#")
		heading := strings.TrimSpace(afterHashes)
		if heading == "" {
			continue
		}
		slug := slugHeading(heading)
		if slug == "" {
			continue
		}
		if _, ok := seen[slug]; ok {
			continue
		}
		seen[slug] = struct{}{}
		list = append(list, SpecAnchor{
			Anchor:  slug,
			Heading: heading,
			Level:   len(trimmed) - len(afterHashes),
		})
	}
	return list
}

func slugHeading(heading string) string {
	var builder strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(heading) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			builder.WriteRune(r)
			lastDash = false
		case r == ' ' || r == '-':
			if !lastDash && builder.Len() > 0 {
				builder.WriteRune('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(builder.String(), "-")
}
