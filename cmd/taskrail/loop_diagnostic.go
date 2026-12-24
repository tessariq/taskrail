package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/tessariq/taskrail/internal/taskrail"
)

// loopReport builds the human report line by line. Every line passes through
// terminalSafe, because most values come from a child or the repository.
type loopReport struct {
	lines    []string
	violated bool // some line named a violation
}

func (r *loopReport) add(format string, args ...any) {
	r.lines = append(r.lines, terminalSafe(fmt.Sprintf(format, args...)))
}

func (r *loopReport) validation(prefix string, validation taskrail.LoopValidation) {
	if validation.Valid {
		r.add("%svalidation: valid", prefix)
		return
	}
	r.add("%svalidation: invalid", prefix)
	r.violations("    ", validation.Violations)
}

func (r *loopReport) violations(label string, violations []taskrail.MachineViolation) {
	for _, violation := range violations {
		suffix := ""
		if violation.Path != nil {
			suffix = " (" + *violation.Path + ")"
		}
		r.add("%s%s: %s%s", label, violation.Code, violation.Message, suffix)
		r.violated = true
	}
}

// terminalSafe escapes everything that is not printable, so that text cannot
// move the cursor, start an escape sequence, reorder the line, or fake a new one.
func terminalSafe(text string) string {
	var safe strings.Builder
	for len(text) > 0 {
		char, size := utf8.DecodeRuneInString(text)
		if strconv.IsPrint(char) && (char != utf8.RuneError || size > 1) {
			safe.WriteString(text[:size])
		} else {
			quoted := strconv.Quote(text[:size])
			safe.WriteString(quoted[1 : len(quoted)-1])
		}
		text = text[size:]
	}
	return safe.String()
}

// renderLoopDiagnostic reports the fields the spec requires of post-child human
// diagnostics (T-473). What to do next comes last, where a terminal shows it.
// recovery describes a pending repository recovery and the outcome it replaced.
func renderLoopDiagnostic(report taskrail.LoopDiagnostic, recovery string) string {
	out := &loopReport{}
	if report.LastIteration == nil {
		out.add("outcome:%s iterations:%d", report.Outcome, report.IterationsCompleted)
	} else {
		out.add("outcome:%s task:%s iterations:%d", report.Outcome, report.LastIteration.TaskID, report.IterationsCompleted)
	}
	out.validation("", report.Validation)
	out.add("git: %s", loopGitText(report))
	out.add("storage: %s at %s", report.Storage.Mode, report.Storage.Root)
	review := report.Review
	out.add("review policy: rounds %d (configured %d, from %s), reviewers per round %d, final-diff review on change %t",
		review.EffectiveMaxRounds, review.ConfiguredMaxRounds, review.Source, review.MaxReviewersPerRound, review.FinalDiffReviewRequiredOnChange)
	if report.LastIteration != nil {
		out.iteration(*report.LastIteration)
	}
	if report.Parallel == nil {
		out.add("remote: %s", report.Remote)
	} else {
		out.batch(report)
	}
	label := "mutation violation: "
	if report.Parallel != nil {
		label = "batch violation: "
	}
	out.violations(label, report.MutationViolations)
	out.violations("process violation: ", report.ProcessViolations)
	if !out.violated {
		out.add("violations: none")
	}
	if recovery != "" {
		out.add("recovery: %s", recovery)
	}
	if report.ProcessMayRemain() {
		out.add("warning: a process started by this loop may still be running and writing; find and stop it before you clean up or start another loop")
	}
	out.add("remaining work: %s", loopRemainingText(report))
	out.add("next: %s", report.NextAction)
	return strings.Join(out.lines, "\n")
}

// loopGitText speaks of HEAD, not of the branch: git.Ref can be the branch the
// loop started on although a child has since committed somewhere else.
func loopGitText(report taskrail.LoopDiagnostic) string {
	git := report.Git
	on := "started on " + git.Ref
	if batch := report.Parallel; batch != nil && git.Ref != batch.Plan.BaseRef {
		on = "started on " + batch.Plan.BaseRef + ", now on " + git.Ref
	}
	if git.HeadBefore == git.HeadAfter && !git.Descendant {
		return fmt.Sprintf("could not be read afterwards; last known HEAD %s (%s)", git.HeadBefore, on)
	}
	// A batch that fails before publication does not read the source again, so
	// starting values that did not change are reported only as such.
	if batch := report.Parallel; batch != nil && report.Outcome != "no_work" &&
		git.Clean && git.HeadBefore == git.HeadAfter && git.Ref == batch.Plan.BaseRef {
		if loopViolated(report.MutationViolations, "source_drift", "publish_interrupted") {
			return fmt.Sprintf("HEAD was at %s on %s when the batch started; it may have changed since, see the violations below", git.HeadBefore, git.Ref)
		}
		return fmt.Sprintf("HEAD at %s, clean, on %s (recorded before the batch started)", git.HeadBefore, git.Ref)
	}
	text := "HEAD unchanged at " + git.HeadAfter
	if git.HeadBefore != git.HeadAfter {
		text = fmt.Sprintf("HEAD moved from %s to %s", git.HeadBefore, git.HeadAfter)
	}
	text += " (" + on + ")"
	if report.LastIteration != nil {
		text += " in the last iteration"
	}
	switch {
	case !git.Descendant:
		text += ", which does not descend from the earlier HEAD"
	case len(git.Commits) == 0:
		text += ", no local commits"
	case len(git.Commits) == 1 && git.Commits[0] == git.HeadAfter:
		text += ", 1 local commit"
	default:
		text += ", local commits " + strings.Join(git.Commits, " ")
	}
	if git.Clean {
		text += ", clean"
	} else {
		text += ", not clean"
	}
	if report.LastIteration != nil && report.LastIteration.Check != nil {
		text += " (observed before the check)"
	}
	return text
}

func loopRemainingText(report taskrail.LoopDiagnostic) string {
	switch {
	case report.RemainingTask != nil:
		return loopPolicyText(*report.RemainingTask)
	case report.Outcome == "no_work":
		return "no eligible task"
	}
	return "not determined"
}

func loopPolicyText(row taskrail.TaskLoopRow) string {
	text := fmt.Sprintf("%s, status %s, policy %s from %s, disposition %s", row.TaskID, row.Status, row.EffectivePolicy, row.Source, row.Disposition)
	if len(row.HeldDependencies) != 0 {
		text += ", held dependencies " + strings.Join(row.HeldDependencies, " ")
	}
	if row.Reason != "" {
		text += ", reason: " + row.Reason
	}
	return text
}

func (r *loopReport) iteration(iteration taskrail.LoopIteration) {
	r.add("task %s: %s", iteration.TaskID, iteration.Outcome)
	r.add("  child: %s", loopExitText(iteration.Child.ExitCode, iteration.Child.Signal, iteration.Child.TimedOut))
	r.evidence(iteration)
	if iteration.Check != nil {
		r.check("  check", *iteration.Check)
	}
}

func (r *loopReport) evidence(iteration taskrail.LoopIteration) {
	r.lifecycle(iteration)
	r.add("  selected: %s", loopPolicyText(iteration.Policy))
	if prompt := iteration.Prompt; prompt.ID != "" {
		r.add("  prompt: %s (%s), template %s, rendered %s", prompt.ID, prompt.Source, prompt.TemplateSHA256, prompt.RenderedSHA256)
	}
}

func (r *loopReport) lifecycle(iteration taskrail.LoopIteration) {
	if iteration.StatusBefore == nil {
		r.add("  lifecycle: not observed")
		return
	}
	// Without a final status the task could not be read, so its IDs are unknown
	// rather than absent.
	missing := "none"
	if iteration.StatusAfter == nil {
		missing = "not observed"
	}
	r.add("  lifecycle: %s, status %s", loopOptional(iteration.LifecycleCandidate, "not determined"), loopChange(iteration.StatusBefore, iteration.StatusAfter, missing))
	r.add("  completion: %s", loopChange(iteration.CompletionIDBefore, iteration.CompletionIDAfter, missing))
	verification := loopChange(iteration.VerificationIDBefore, iteration.VerificationIDAfter, missing)
	for _, id := range []struct {
		label string
		value *string
	}{
		{"previous verification", iteration.VerificationPreviousIDAfter},
		{"observed completion", iteration.ObservedCompletionID},
		{"audit pass", iteration.AuditPassVerificationID},
		{"audit pass observed completion", iteration.AuditPassObservedCompletionID},
	} {
		if id.value != nil {
			verification += ", " + id.label + " " + *id.value
		}
	}
	r.add("  verification: %s", verification)
}

func (r *loopReport) check(label string, check taskrail.LoopCheckEvidence) {
	r.add("%s: %s, %s", label, check.Path, loopExitText(check.ExitCode, check.Signal, check.TimedOut))
	r.violations("    ", check.MutationViolations)
	r.violations("    ", check.ProcessViolations)
}

func (r *loopReport) batch(report taskrail.LoopDiagnostic) {
	batch := *report.Parallel
	for _, worker := range batch.Workers {
		r.worker(report, worker)
	}
	// A refused review preflight starts no worker, so only the plan names its tasks.
	for _, id := range batch.Delivery.PendingTasks {
		if !slices.ContainsFunc(batch.Workers, func(worker taskrail.ParallelWorker) bool { return worker.Task.TaskID == id }) {
			r.add("task %s: not published, no worker started", id)
		}
	}
	for _, child := range batch.Integration.Children {
		if child.Role == "aggregate_gate" {
			r.add("aggregate child: %s, %s", child.Outcome, loopExitText(child.Child.ExitCode, child.Child.Signal, child.Child.TimedOut))
		}
	}
	if check := batch.Integration.Check; check != nil {
		r.check("final check", check.Evidence)
	}
	if batch.Integration.Workspace != nil {
		r.workspace("", "integration workspace", *batch.Integration.Workspace, batch.Integration.CleanupFailed)
	}
	r.delivery(batch.Delivery)
}

func (r *loopReport) worker(report taskrail.LoopDiagnostic, worker taskrail.ParallelWorker) {
	id := worker.Task.TaskID
	if slices.Contains(report.Parallel.Delivery.PublishedTasks, id) {
		r.add("task %s: published as %s", id, loopOptional(worker.IntegratedCommit, "an unknown commit"))
	} else {
		r.unpublished(report, worker)
	}
	r.violations("  ", worker.Violations)
	if worker.Workspace != nil {
		label := "workspace"
		if worker.CandidateCommit != nil {
			label += " with candidate " + *worker.CandidateCommit
		}
		r.workspace("  ", label, *worker.Workspace, loopViolated(worker.Violations, "cleanup_failed"))
	}
}

func (r *loopReport) unpublished(report taskrail.LoopDiagnostic, worker taskrail.ParallelWorker) {
	integration := report.Parallel.Integration
	r.add("task %s: %s, worker outcome %s", worker.Task.TaskID, loopUnpublishedText(report, worker), worker.Outcome)
	r.add("  child: %s", loopExitText(worker.Child.ExitCode, worker.Child.Signal, worker.Child.TimedOut))
	if worker.Iteration != nil {
		r.evidence(*worker.Iteration)
		// The report's own validation covers only the source repository.
		if worker.Iteration.StatusBefore != nil {
			r.validation("  worker ", worker.Iteration.Validation)
		}
	} else {
		r.add("  selected: %s", loopPolicyText(worker.Task))
	}
	for _, child := range integration.Children {
		if child.TaskID != nil && *child.TaskID == worker.Task.TaskID {
			r.add("  conflict child: %s, %s", child.Outcome, loopExitText(child.Child.ExitCode, child.Child.Signal, child.Child.TimedOut))
		}
	}
	if worker.Check != nil {
		r.check("  check", worker.Check.Evidence)
	}
	if worker.IntegratedCommit != nil && integration.Workspace != nil && !integration.CleanupFailed && loopHasRepository(*integration.Workspace) {
		r.add("  integrated as %s in the integration workspace", *worker.IntegratedCommit)
	} else if worker.Workspace == nil && (worker.Iteration != nil || !loopViolated(worker.Violations, "interrupted")) {
		r.add("  workspace removed")
	}
	if worker.Outcome == "completed_pass" && len(worker.Violations) == 0 && len(report.MutationViolations)+len(report.ProcessViolations) != 0 {
		r.add("  no failure of its own; the batch violations below apply")
	}
}

// loopUnpublishedText claims that a task was not published only when the loop
// knows it. An interrupted fast-forward or an unanswered review operation may
// have taken effect for the tasks it carried.
func loopUnpublishedText(report taskrail.LoopDiagnostic, worker taskrail.ParallelWorker) string {
	if worker.Integrated && (loopViolated(report.MutationViolations, "publish_interrupted") || report.Parallel.Delivery.Publication == "unknown") {
		return "publication not confirmed"
	}
	return "not published"
}

func loopViolated(violations []taskrail.MachineViolation, codes ...string) bool {
	return slices.ContainsFunc(violations, func(violation taskrail.MachineViolation) bool { return slices.Contains(codes, violation.Code) })
}

// workspace names a retained directory. A failed clone, rebuild, or cleanup, or
// a child, can leave the recorded path without a directory or without commits.
func (r *loopReport) workspace(indent, label, path string, cleanupFailed bool) {
	switch _, err := os.Lstat(path); {
	case errors.Is(err, fs.ErrNotExist):
		r.add("%s%s missing: %s", indent, label, path)
	case !loopHasRepository(path):
		r.add("%s%s has no Git repository: %s", indent, label, path)
	case cleanupFailed:
		r.add("%s%s may be incomplete after a failed cleanup: %s", indent, label, path)
	default:
		r.add("%sretained %s: %s", indent, label, path)
	}
}

func loopHasRepository(workspace string) bool {
	_, err := os.Lstat(filepath.Join(workspace, ".git"))
	return !errors.Is(err, fs.ErrNotExist)
}

func (r *loopReport) delivery(delivery taskrail.ParallelDelivery) {
	r.add("remote: %s", delivery.Remote)
	if delivery.Mode != "review" {
		return
	}
	r.add("review delivery to %s: publication %s, head %s", delivery.TargetRef, delivery.Publication, loopOptional(delivery.HeadAfter, "not confirmed"))
	for _, operation := range delivery.Operations {
		change := operation.Request.ChangeID
		if operation.Result != nil && operation.Result.ChangeID != nil {
			change = operation.Result.ChangeID
		}
		r.add("  %s: %s, branch %s, change %s", operation.Request.Operation, operation.Outcome, operation.Request.SourceRef, loopOptional(change, "none"))
	}
}

func loopExitText(exitCode *int, signal *string, timedOut bool) string {
	text := "no exit status"
	switch {
	case signal != nil:
		text = "ended by signal " + *signal
	case exitCode != nil:
		text = "exit " + strconv.Itoa(*exitCode)
	}
	if timedOut {
		text += ", timed out"
	}
	return text
}

func loopChange(before, after *string, missingAfter string) string {
	from, to := loopOptional(before, "none"), loopOptional(after, missingAfter)
	if from == to {
		return to + " (unchanged)"
	}
	return from + " -> " + to
}

func loopOptional(value *string, missing string) string {
	if value == nil {
		return missing
	}
	return *value
}
