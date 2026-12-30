package taskrail

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"

	"github.com/tessariq/taskrail/internal/repolock"
)

// LoopDiagnostic is the terminal report for one sequential loop invocation.
// It contains observations only; recovery remains an explicit operator action.
type LoopDiagnostic struct {
	Outcome             string         `json:"outcome"`
	LastIteration       *LoopIteration `json:"last_iteration"`
	IterationsCompleted int            `json:"iterations_completed"`
	RemainingTask       *TaskLoopRow   `json:"remaining_task"`
	// Validation is repository validity only. Mutation and process violations
	// never make a valid repository invalid.
	Validation         ValidationResult    `json:"validation"`
	Git                LoopGitDiagnostic   `json:"git"`
	Storage            LoopStorageSnapshot `json:"storage"`
	Review             LoopReviewPolicy    `json:"review"`
	Execution          LoopExecutionBudget `json:"execution"`
	Executable         LoopExecutable      `json:"executable"`
	MutationViolations []MachineViolation  `json:"mutation_violations"`
	ProcessViolations  []MachineViolation  `json:"process_violations"`
	Remote             string              `json:"remote"`
	NextAction         string              `json:"next_action"`
	Parallel           *ParallelBatch      `json:"parallel"`
	// GitReread says that Git describes the repository after the last check, not before it.
	GitReread bool `json:"-"`
}

// ProcessMayRemain reports whether a process that this loop started may still be
// running and writing. A violation may name only the pipe that was closed.
func (d LoopDiagnostic) ProcessMayRemain() bool {
	if last := d.LastIteration; last != nil && (last.Child.MayRemain || last.Check != nil && last.Check.uncontained != nil) {
		return true
	}
	if d.Parallel == nil {
		return false
	}
	if d.Parallel.Delivery.mayRemain {
		return true
	}
	for _, worker := range d.Parallel.Workers {
		if worker.Child.MayRemain || worker.Check != nil && worker.Check.Evidence.uncontained != nil {
			return true
		}
	}
	integration := d.Parallel.Integration
	return integration.Check != nil && integration.Check.Evidence.uncontained != nil ||
		slices.ContainsFunc(integration.Children, func(child ParallelIntegrationChild) bool { return child.Child.MayRemain })
}

type LoopExecutable struct {
	InvocationID string `json:"invocation_id"`
	Path         string `json:"path"`
	SHA256       string `json:"sha256"`
}

type LoopGitDiagnostic struct {
	Ref        string   `json:"ref"`
	HeadBefore string   `json:"head_before"`
	HeadAfter  string   `json:"head_after"`
	Clean      bool     `json:"clean"`
	Descendant bool     `json:"descendant"`
	Commits    []string `json:"commits"`
}

// LoopExecute runs one foreground child at a time. Only a fully validated and
// delivered completed pass can reach another read-only selection.
func (s *Service) LoopExecute(ctx context.Context, invocation LoopInvocation) (LoopDiagnostic, error) {
	return s.loopExecute(ctx, invocation, false)
}

// LoopExecuteWithPreparedResultFile runs a loop after the CLI has retained the
// result destination identity that it will use for terminal publication.
func (s *Service) LoopExecuteWithPreparedResultFile(ctx context.Context, invocation LoopInvocation, result *LoopResultFile) (LoopDiagnostic, error) {
	if result == nil {
		return LoopDiagnostic{}, invalidArgumentsf("loop execution requires a prepared --result-file")
	}
	if err := s.ValidateLoopResultFile(result); err != nil {
		return LoopDiagnostic{}, err
	}
	invocation.ResultFile = result.path
	return s.loopExecute(ctx, invocation, true)
}

// loopExecute returns an error only for a refusal, before any child has started.
func (s *Service) loopExecute(ctx context.Context, invocation LoopInvocation, preparedResultFile bool) (LoopDiagnostic, error) {
	report, err := s.runLoop(ctx, invocation, preparedResultFile)
	if err != nil && loopFailureInterrupted(ctx) {
		err = fmt.Errorf("the loop was interrupted before any task started: %w; preflight ended with: %w", context.Cause(ctx), err)
	}
	return report, err
}

func (s *Service) runLoop(ctx context.Context, invocation LoopInvocation, preparedResultFile bool) (report LoopDiagnostic, err error) {
	if invocation.DryRun {
		return LoopDiagnostic{}, invalidArgumentsf("loop execution does not accept --dry-run")
	}
	if invocation.Delivery == "review" && !preparedResultFile {
		return LoopDiagnostic{}, invalidArgumentsf("--delivery review requires a prepared --result-file")
	}
	snapshot, err := s.LoopPreflight(invocation)
	if err != nil {
		return LoopDiagnostic{}, err
	}
	invocation = snapshot.Invocation()
	if snapshot.prompt, err = s.freezeLoopPrompt(snapshot); err != nil {
		return LoopDiagnostic{}, err
	}
	if min(invocation.Parallel, invocation.MaxIterations) > 1 {
		return s.loopParallelExecute(ctx, invocation, snapshot)
	}
	if err := s.authorizeLoopExecutionPrompts(snapshot, "task-implementation"); err != nil {
		return LoopDiagnostic{}, err
	}
	selection, err := s.loopFrozenSelection(snapshot)
	if err != nil {
		return LoopDiagnostic{}, err
	}
	if selection.SelectedTask != nil {
		if _, err := s.loopDryRunPrompt(snapshot, *selection.SelectedTask); err != nil {
			return LoopDiagnostic{}, err
		}
	}
	ownership, err := s.beginLoopOwnership(ctx)
	if err != nil {
		return LoopDiagnostic{}, err
	}
	defer func() { err = ownership.finish(&report, err) }()

	diagnostic := loopDiagnosticBase(snapshot, ownership)
	if selection.Action == "none" {
		diagnostic.Outcome = "no_work"
		diagnostic.NextAction = "Inspect task loop policy and explicitly allow eligible work before another loop invocation."
		return diagnostic, nil
	}
	if selection.Action != "run" || selection.SelectedTask == nil {
		return LoopDiagnostic{}, WithMachineErrorCode(MachineCodeValidationFailed, fmt.Errorf("loop selection is invalid: %s", selection.Reason))
	}

	for {
		iteration, completed, mutation, process := s.runLoopIteration(ctx, snapshot, ownership, *selection.SelectedTask)
		if completed == 0 && loopViolationReported(process, loopInterruptedCode) {
			// No child ran, so the last iteration stays the one before.
			diagnostic.RemainingTask = selection.SelectedTask
			diagnostic.interrupt(process[0], "Start a new loop invocation to continue with "+iteration.TaskID+".")
			return diagnostic, nil
		}
		diagnostic.LastIteration = &iteration
		diagnostic.IterationsCompleted += completed
		diagnostic.MutationViolations = mutation
		diagnostic.ProcessViolations = process
		// Capture delivery before the read-only gate, which may move refs or
		// dirty the tree. A failed check must not replace these Git observations.
		diagnostic.Git = s.loopPostflightDelivery(ctx, snapshot, iteration, mutation)
		var checkErr error
		if iteration.Outcome == "completed_pass" && snapshot.check != nil {
			iteration.Check, checkErr = s.runDeliveredCheck(ctx, snapshot, ownership)
			if errors.Is(checkErr, errLoopCheckFailed) {
				iteration.Outcome = "check_failed"
			}
		}
		diagnostic.Validation = s.loopPostflightValidation() // the check may have changed files
		if iteration.Outcome != "completed_pass" {
			diagnostic.Outcome = iteration.Outcome
			diagnostic.NextAction = loopNextAction(iteration.Outcome, iteration.TaskID)
			return diagnostic, nil
		}
		if ctx.Err() != nil {
			diagnostic.interruptDelivered(ctx, checkErr)
			return diagnostic, nil
		}

		var done bool
		selection, snapshot, done = s.loopExecuteAdvance(ctx, &diagnostic, invocation, snapshot)
		if done {
			return diagnostic, nil
		}
	}
}

// loopExecuteAdvance reselects after a passing iteration and refreezes the
// snapshot for the next one. When it reports done, diagnostic holds the final
// outcome and the returned selection and snapshot must not be used.
func (s *Service) loopExecuteAdvance(ctx context.Context, diagnostic *LoopDiagnostic, invocation LoopInvocation, snapshot LoopPreflightSnapshot) (TaskLoopSelectionResult, LoopPreflightSnapshot, bool) {
	selection, err := rereadInterrupted(ctx, s.TaskLoopSelect)
	fail := func(nextAction string) (TaskLoopSelectionResult, LoopPreflightSnapshot, bool) {
		diagnostic.Outcome, diagnostic.NextAction = "invalid_postflight", nextAction
		s.refreshLoopGit(ctx, snapshot, diagnostic)
		return selection, snapshot, true
	}
	if err != nil {
		diagnostic.Validation = ValidationResult{Violations: Violations{errorViolation(err)}}
		return fail("Inspect repository selection evidence before another loop invocation.")
	}
	if selection.Action != "none" && (selection.Action != "run" || selection.SelectedTask == nil) {
		diagnostic.Validation = ValidationResult{Violations: selection.Violations}
		return fail("Inspect repository validation and task loop policy before retrying manually.")
	}
	if ctx.Err() != nil {
		diagnostic.interruptDelivered(ctx, nil)
		diagnostic.RemainingTask = selection.SelectedTask
		return selection, snapshot, true
	}
	if selection.Action == "none" {
		diagnostic.Outcome = "no_work"
		diagnostic.NextAction = "No eligible allowed task remains; inspect task loop policy before another invocation."
		return selection, snapshot, true
	}
	if diagnostic.IterationsCompleted >= invocation.MaxIterations {
		diagnostic.Outcome = "iteration_limit"
		diagnostic.RemainingTask = selection.SelectedTask
		diagnostic.NextAction = "Review the remaining allowed task and start a new loop invocation with an explicit iteration budget."
		return selection, snapshot, true
	}
	next, err := rereadInterrupted(ctx, func() (LoopPreflightSnapshot, error) { return s.nextLoopIterationSnapshot(snapshot) })
	if err != nil {
		diagnostic.addMutationOnce("postflight_evidence_missing", "could not read the repository before the next task: ", err.Error())
		diagnostic.RemainingTask = selection.SelectedTask
		return fail("Inspect repository postflight evidence before another loop invocation.")
	}
	if _, err := s.loopDryRunPrompt(next, *selection.SelectedTask); err != nil {
		diagnostic.MutationViolations = append(diagnostic.MutationViolations, MachineViolation{Code: "prompt_changed", Message: err.Error()})
		diagnostic.RemainingTask = selection.SelectedTask
		return fail("Inspect the replacement prompt files before another loop invocation.")
	}
	return selection, next, false
}

// refreshLoopGit looks at Git again after a delivered task, because the
// repository has changed or become unreadable since (T-470).
func (s *Service) refreshLoopGit(ctx context.Context, snapshot LoopPreflightSnapshot, diagnostic *LoopDiagnostic) {
	git, err := s.rereadLoopGitSnapshot(ctx)
	if err != nil {
		diagnostic.Git.markUnread()
		diagnostic.addMutationOnce("postflight_evidence_missing", "could not read Git state before the next task: ", err.Error())
		return
	}
	diagnostic.Git, diagnostic.GitReread = s.observedLoopGitDiagnostic(ctx, snapshot, git), true
	diagnostic.Git.Ref = snapshot.Git().Ref // a sequential report names the branch the loop started on
}

func loopDiagnosticBase(snapshot LoopPreflightSnapshot, ownership *loopOwnership) LoopDiagnostic {
	git := snapshot.Git()
	review := snapshot.Review()
	return LoopDiagnostic{
		Validation:         ValidationResult{Valid: true, Violations: []MachineViolation{}},
		Git:                LoopGitDiagnostic{Ref: git.Ref, HeadBefore: git.Head, HeadAfter: git.Head, Clean: git.Clean, Descendant: true, Commits: []string{}},
		Storage:            snapshot.Storage(),
		Review:             LoopReviewPolicy{ConfiguredMaxRounds: review.ConfiguredMaxRounds, EffectiveMaxRounds: review.EffectiveMaxRounds, MaxReviewersPerRound: review.MaxReviewersPerRound, FinalDiffReviewRequiredOnChange: review.FinalDiffReviewRequiredOnChange, Source: review.Source},
		Execution:          loopExecutionBudget(snapshot.Invocation()),
		Executable:         LoopExecutable{InvocationID: ownership.invocation, Path: ownership.executable.Path, SHA256: ownership.executable.SHA256},
		MutationViolations: []MachineViolation{}, ProcessViolations: []MachineViolation{}, Remote: "not_checked", Parallel: nil,
	}
}

func (s *Service) runLoopIteration(ctx context.Context, snapshot LoopPreflightSnapshot, ownership *loopOwnership, selected TaskLoopRow) (LoopIteration, int, []MachineViolation, []MachineViolation) {
	iteration, completed, mutation, process := s.runLoopIterationTo(ctx, snapshot, ownership, selected, nil, nil)
	if completed != 0 {
		if err := ownership.checkExecutable(); err != nil {
			mutation = append(mutation, MachineViolation{Code: "executable_changed", Message: err.Error()})
			iteration.Outcome = "invalid_postflight"
		}
	}
	return iteration, completed, mutation, process
}

// runDeliveredCheck is runLoopCheck for a sequential loop. A check that changed
// the staged executable fails like one that changed the repository.
func (s *Service) runDeliveredCheck(ctx context.Context, snapshot LoopPreflightSnapshot, ownership *loopOwnership) (*LoopCheckEvidence, error) {
	evidence, checkErr := s.runLoopCheck(ctx, snapshot)
	if evidence == nil {
		return nil, checkErr
	}
	if err := ownership.checkExecutable(); err != nil {
		evidence.MutationViolations = sortedByContractKey(append(evidence.MutationViolations, MachineViolation{Code: "executable_changed", Message: err.Error()}), violationOrderKey)
		if checkErr == nil {
			checkErr = errLoopCheckFailed
		}
	}
	return evidence, checkErr
}

func (s *Service) runLoopIterationTo(ctx context.Context, snapshot LoopPreflightSnapshot, ownership *loopOwnership, selected TaskLoopRow, stdout, stderr io.Writer, sequence ...*repolock.FollowupSequence) (LoopIteration, int, []MachineViolation, []MachineViolation) {
	prompt, err := s.loopDryRunPrompt(snapshot, selected)
	if err != nil {
		return LoopIteration{TaskID: selected.TaskID, Outcome: "invalid_postflight", Policy: selected}, 0, []MachineViolation{{Code: "prompt_changed", Message: err.Error()}}, []MachineViolation{}
	}
	task, _ := taskByIDFromSlice(s.mustLoadTasks(), selected.TaskID)
	if task == nil {
		return LoopIteration{TaskID: selected.TaskID, Outcome: "invalid_postflight", Policy: selected, Prompt: loopIterationPrompt(prompt)}, 0, []MachineViolation{{Code: "postflight_evidence_missing", Message: "selected task is unavailable"}}, []MachineViolation{}
	}
	identity, err := ownership.delegate(s.loopDelegationGrant(selected.TaskID, sequence...))
	if err != nil {
		code := "lock_delegation_failed"
		if ownership.executableChanged {
			code = "executable_changed"
		}
		return LoopIteration{TaskID: selected.TaskID, Outcome: "invalid_postflight", Policy: selected, Prompt: loopIterationPrompt(prompt)}, 0, []MachineViolation{{Code: code, Message: err.Error()}}, []MachineViolation{}
	}
	execution, launchErr := launchLoopChild(loopChildLaunch{Command: snapshot.Invocation().Child, Context: ctx, Timeout: snapshot.Invocation().Timeout, Prompt: []byte(prompt.Content), RepositoryRoot: s.paths.WorktreeRoot, Identity: identity, Stdout: stdout, Stderr: stderr})
	if launchErr != nil {
		violation := MachineViolation{Code: "launch_failed", Message: launchErr.Error()}
		if errors.Is(launchErr, errLoopInterrupted) {
			violation = loopInterruptViolation(ctx, "before the child for "+selected.TaskID+" started")
		}
		return LoopIteration{TaskID: selected.TaskID, Outcome: "child_failed", Child: loopIterationChild(execution), Policy: selected, Prompt: loopIterationPrompt(prompt)}, 0, []MachineViolation{}, []MachineViolation{violation}
	}
	planningDir, verifyDir := s.loopManagedInputPaths()
	finalValidation := s.loopPostflightValidation()
	finalTask, state, reports, paths := s.loopPostflightLifecycle(selected.TaskID)
	iteration := deriveLoopLifecycle(loopLifecycleEvidence{TaskID: selected.TaskID, StatusBefore: task.Frontmatter.Status,
		CompletionIDBefore: task.Frontmatter.CompletionID, VerificationIDBefore: task.Frontmatter.LastVerificationID,
		VerificationPreviousIDBefore: task.Frontmatter.LastVerificationPreviousID, Task: finalTask, State: state,
		Reports: reports, PreflightVerificationIDs: loopFrozenVerificationIDsSet(snapshot.Inputs(), planningDir, verifyDir),
		VerificationPaths: loopVerificationPathEvidence{Final: paths}, Validation: finalValidation, Child: execution, Policy: selected, Prompt: prompt})
	iteration.Validation = finalValidation
	var mutation []MachineViolation
	retryInterruptedUntil(ctx, func() bool {
		mutation = s.loopPostflightMutations(snapshot, iteration)
		return len(mutation) == 0
	})
	if len(mutation) != 0 {
		iteration.Outcome = "invalid_postflight"
	}
	process := append(loopProcessViolations(execution), loopChildStartViolations(execution)...)
	switch {
	case execution.interrupted() && !execution.ExitedFirst:
		process = append(process, loopInterruptViolation(ctx, "while the child for "+selected.TaskID+" ran"))
	case execution.interrupted():
		process = append(process, loopInterruptViolation(ctx, "after the child for "+selected.TaskID+" exited but before its output ended"))
	}
	if len(process) != 0 && iteration.Outcome == "completed_pass" {
		iteration.Outcome = "child_failed"
	}
	if candidate := valueOrEmpty(iteration.LifecycleCandidate); candidate != "completed_pass" && iteration.Outcome == candidate {
		// The child's own exit code says success, so it cannot explain the stop (T-470).
		process = append(process, MachineViolation{Code: "task_not_passed", Message: fmt.Sprintf("the child exited successfully but left %s with status %s and lifecycle result %s", selected.TaskID, valueOrEmpty(iteration.StatusAfter), candidate)})
	}
	completed := 0
	if execution.PID != 0 {
		completed = 1
	}
	return iteration, completed, mutation, process
}

// loopPostflightMutations compares the repository a child left with its frozen
// preflight and the delivery its lifecycle claims.
func (s *Service) loopPostflightMutations(snapshot LoopPreflightSnapshot, iteration LoopIteration) []MachineViolation {
	postInputs, inputErr := loopInputBytes(s.paths)
	postGit, gitErr := loopGitSnapshot(s.paths.WorktreeRoot, s.paths.GitDir)
	rootRefs, refErr := loopRootRefCandidates(s.paths.GitDir, s.paths.GitCommonDir)
	gitConfig, configErr := loopGitConfigSnapshot(s.paths.GitDir, s.paths.GitCommonDir)
	hidden, hiddenErr := loopHiddenEdits(s.paths.WorktreeRoot)
	planningDir, verifyDir := s.loopManagedInputPaths()
	if inputErr != nil || gitErr != nil || refErr != nil || configErr != nil || hiddenErr != nil {
		return []MachineViolation{{Code: "postflight_evidence_missing", Message: fmt.Sprintf("could not collect postflight repository evidence: inputs=%v git=%v root_refs=%v git_config=%v hidden_edits=%v", inputErr, gitErr, refErr, configErr, hiddenErr)}}
	}
	mutation := checkLoopIntegrity(loopIntegrityEvidence{Preflight: snapshot, SelectedTask: iteration.TaskID, PlanningDir: planningDir,
		VerifyDir: verifyDir, Inputs: postInputs, Git: postGit, RootRefs: rootRefs,
		GitConfig: gitConfig,
		Storage:   loopStoragePointer(s.paths), Review: loopReviewPointer(snapshot)})
	_, deliveryViolations := validateLoopDelivery(loopDeliveryEvidence{Root: s.paths.WorktreeRoot, Preflight: snapshot, Postflight: postGit,
		PostflightInputs: postInputs, PlanningDir: planningDir, VerifyDir: verifyDir,
		SelectedTask: iteration.TaskID, LifecycleCandidate: valueOrEmpty(iteration.LifecycleCandidate), IntegrityViolations: mutation, ChildFailed: iteration.Outcome == "child_failed"})
	mutation = append(mutation, deliveryViolations...)
	if iteration.Outcome != "child_failed" { // as for visible edits
		mutation = append(mutation, hiddenEditViolations(s.paths.WorktreeRoot, snapshot.hidden, hidden)...)
		mutation = append(mutation, hiddenFileViolations(s.paths.WorktreeRoot, filepath.ToSlash(relPath(s.paths.RepoRoot, s.paths.ArtifactsDir)), snapshot.ignored)...)
	}
	return mutation
}

func (s *Service) loopPostflightValidation() ValidationResult {
	result, err := s.Validate()
	if err != nil {
		return ValidationResult{Violations: Violations{errorViolation(err)}}
	}
	return result
}

func (s *Service) loopPostflightLifecycle(taskID string) (*Task, *State, map[string]VerificationArtifact, map[string]string) {
	state, _ := s.loadState()
	tasks, _ := s.loadTasks()
	task, _ := taskByIDFromSlice(tasks, taskID)
	inputs, _ := loopInputBytes(s.paths)
	_, verifyDir := s.loopManagedInputPaths()
	reports := make(map[string]VerificationArtifact)
	paths := make(map[string]string)
	for inputPath, report := range loopVerificationReports(inputs, verifyDir) {
		reports[report.VerificationID] = report
		paths[report.VerificationID] = inputPath
	}
	return task, state, reports, paths
}

func (s *Service) loopPostflightDelivery(ctx context.Context, snapshot LoopPreflightSnapshot, iteration LoopIteration, integrity []MachineViolation) LoopGitDiagnostic {
	postflight, err := s.rereadLoopGitSnapshot(ctx)
	if err != nil {
		return unreadLoopGitDiagnostic(snapshot)
	}
	inputs, _ := loopInputBytes(s.paths)
	planningDir, verifyDir := s.loopManagedInputPaths()
	delivery, _ := validateLoopDelivery(loopDeliveryEvidence{Root: s.paths.WorktreeRoot, Preflight: snapshot, Postflight: postflight,
		PostflightInputs: inputs, PlanningDir: planningDir, VerifyDir: verifyDir,
		SelectedTask: iteration.TaskID, LifecycleCandidate: valueOrEmpty(iteration.LifecycleCandidate), IntegrityViolations: integrity, ChildFailed: iteration.Outcome == "child_failed"})
	if !delivery.Descendant {
		delivery.Descendant, delivery.Commits = s.rereadLoopHistory(ctx, delivery.HeadBefore, delivery.HeadAfter)
	}
	return loopGitDiagnostic(delivery)
}

// unreadLoopGitDiagnostic stands for a repository that could not be read. The
// contract has no value for an unobserved HEAD, so this repeats the last observed
// one and claims neither a clean tree nor a descendant.
func unreadLoopGitDiagnostic(snapshot LoopPreflightSnapshot) LoopGitDiagnostic {
	return LoopGitDiagnostic{Ref: snapshot.Git().Ref, HeadBefore: snapshot.Git().Head, HeadAfter: snapshot.Git().Head, Commits: []string{}}
}

// markUnread records that a later look failed. A HEAD already seen to move stays
// reported; an unmoved one reads as in unreadLoopGitDiagnostic.
func (g *LoopGitDiagnostic) markUnread() {
	g.Clean = false
	if g.HeadAfter == g.HeadBefore {
		g.Descendant = false
	}
}

func (s *Service) loopManagedInputPaths() (string, string) {
	planning := filepath.ToSlash(relPath(s.paths.RepoRoot, s.paths.PlanningDir))
	verify := filepath.ToSlash(relPath(s.paths.RepoRoot, s.paths.VerifyDir))
	return planning, verify
}

func loopGitDiagnostic(delivery LoopDelivery) LoopGitDiagnostic {
	return LoopGitDiagnostic{Ref: delivery.Ref, HeadBefore: delivery.HeadBefore, HeadAfter: delivery.HeadAfter,
		Clean: delivery.Clean, Descendant: delivery.Descendant, Commits: append([]string{}, delivery.Commits...)}
}

// nextLoopIterationSnapshot moves only the per-child evidence boundary after a
// delivered pass. Invocation policy remains the immutable values captured once.
func (s *Service) nextLoopIterationSnapshot(previous LoopPreflightSnapshot) (LoopPreflightSnapshot, error) {
	inputs, err := loopInputBytes(s.paths)
	if err != nil {
		return LoopPreflightSnapshot{}, err
	}
	git, err := loopGitSnapshot(s.paths.WorktreeRoot, s.paths.GitDir)
	if err != nil {
		return LoopPreflightSnapshot{}, err
	}
	rootRefs, err := loopRootRefCandidates(s.paths.GitDir, s.paths.GitCommonDir)
	if err != nil {
		return LoopPreflightSnapshot{}, err
	}
	gitConfig, err := loopGitConfigSnapshot(s.paths.GitDir, s.paths.GitCommonDir)
	if err != nil {
		return LoopPreflightSnapshot{}, err
	}
	hidden, err := loopHiddenEdits(s.paths.WorktreeRoot)
	if err != nil {
		return LoopPreflightSnapshot{}, err
	}
	// What was ignored stays that of the start, because an earlier child may have added
	// a rule that hides a file of the next (T-615).
	return LoopPreflightSnapshot{invocation: previous.Invocation(), inputs: inputs, git: git, ignored: previous.ignored,
		storage: previous.Storage(), review: previous.Review(), lock: previous.Lock(), rootRefs: rootRefs, gitConfig: gitConfig, hidden: hidden, check: previous.check, prompt: previous.prompt, identities: previous.identities}, nil
}

func (s *Service) authorizeLoopExecutionPrompts(snapshot LoopPreflightSnapshot, ids ...string) error {
	authorization := snapshot.Invocation().AllowPromptOverrideSHA256
	replacements, err := s.loopPromptReplacementDigests(snapshot, ids...)
	if err != nil {
		return err
	}
	if len(replacements) == 0 && authorization != "" {
		return invalidArgumentsf("--allow-prompt-override-sha256 requires a replacement prompt")
	}
	if len(replacements) != 0 {
		if len(replacements) != 1 {
			return WithMachineErrorCode(MachineCodePromptInvalid, fmt.Errorf("parallel replacement prompts require one shared authorized template SHA-256"))
		}
		if _, ok := replacements[authorization]; ok {
			return nil
		}
		return WithMachineErrorCode(MachineCodePromptInvalid, fmt.Errorf("replacement prompt authorization does not match its template SHA-256"))
	}
	return nil
}

func (s *Service) loopPromptReplacementDigests(snapshot LoopPreflightSnapshot, ids ...string) (map[string]struct{}, error) {
	replacements := make(map[string]struct{})
	for _, id := range ids {
		template, source, _, err := s.loopPromptTemplate(snapshot, id)
		if err != nil {
			return nil, err
		}
		if source == "replacement" {
			replacements[promptDigest(template)] = struct{}{}
		}
	}
	return replacements, nil
}

// requireRenderableLoopPrompts refuses tokens that no child could render. An
// integration prompt is otherwise first rendered after the workers finished (T-586).
func (s *Service) requireRenderableLoopPrompts(snapshot LoopPreflightSnapshot, ids ...string) error {
	for _, id := range ids {
		template, source, replacementPath, err := s.loopPromptTemplate(snapshot, id)
		if err != nil {
			return err
		}
		if source != "replacement" {
			continue
		}
		declared := make(map[string]struct{})
		for _, name := range promptTokenDeclarations[id] {
			declared[name] = struct{}{}
		}
		if err := validatePromptTokenReferences(template, declared); err != nil {
			return WithMachineErrorCode(MachineCodePromptInvalid, fmt.Errorf("invalid prompt replacement %s: %w", *replacementPath, err))
		}
	}
	return nil
}

func loopExecutionBudget(invocation LoopInvocation) LoopExecutionBudget {
	budget := LoopExecutionBudget{TimeoutSource: "none"}
	if invocation.Timeout != nil {
		value := invocation.Timeout.String()
		budget.Timeout = &value
		budget.TimeoutSource = "flag"
	}
	return budget
}

func loopProcessViolations(execution loopChildExecution) []MachineViolation {
	violations := []MachineViolation{}
	if execution.TimedOut {
		violations = append(violations, MachineViolation{Code: "timeout", Message: "child exceeded its per-child timeout"})
	}
	if execution.Containment.Survivors {
		violations = append(violations, MachineViolation{Code: "survivors", Message: "contained child process has survivors"})
	}
	if execution.ContainmentError != nil {
		violations = append(violations, MachineViolation{Code: "containment_failed", Message: execution.ContainmentError.Error()})
	}
	return violations
}

// loopChildStartViolations explains failed launches and prompt or output
// transport. A child that fails, times out, or is interrupted before it reads its prompt
// also breaks the pipe, but its end already explains the failure.
func loopChildStartViolations(execution loopChildExecution) []MachineViolation {
	violations := []MachineViolation{}
	if execution.SpawnError != nil {
		violations = append(violations, MachineViolation{Code: "launch_failed", Message: execution.SpawnError.Error()})
	}
	stdinErr := execution.StdinError
	exitedNonzero := execution.Signal == "" && execution.ExitCode != nil && *execution.ExitCode != 0
	if execution.TimedOut || execution.interrupted() || exitedNonzero {
		stdinErr = nil
	}
	if err := errors.Join(stdinErr, execution.StdoutError, execution.StderrError); err != nil {
		violations = append(violations, MachineViolation{Code: "child_stream_failed", Message: err.Error()})
	}
	return violations
}

func loopNextAction(outcome, taskID string) string {
	return fmt.Sprintf("Inspect %s and use existing lifecycle, verify, and Git recovery commands before another loop invocation.", taskID)
}

func taskByIDFromSlice(tasks []*Task, id string) (*Task, bool) {
	for _, task := range tasks {
		if task.Frontmatter.ID == id {
			return task, true
		}
	}
	return nil, false
}

func (s *Service) mustLoadTasks() []*Task {
	tasks, _ := s.loadTasks()
	return tasks
}

func loopFrozenVerificationIDsSet(inputs map[string][]byte, planningDir, verifyDir string) map[string]struct{} {
	ids := loopFrozenVerificationIDs(inputs, planningDir, verifyDir)
	result := make(map[string]struct{}, len(ids))
	for id := range ids {
		result[id] = struct{}{}
	}
	return result
}

func loopStoragePointer(paths Paths) *LoopStorageSnapshot {
	return &LoopStorageSnapshot{Mode: string(paths.Storage.Mode), Root: paths.Storage.Root}
}

func loopReviewPointer(snapshot LoopPreflightSnapshot) *LoopReviewSnapshot {
	review := snapshot.Review()
	return &review
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
