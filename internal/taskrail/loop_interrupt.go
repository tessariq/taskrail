package taskrail

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// errLoopInterrupted reports a child, check, or adapter that an interrupt ended
// or kept from starting. It says nothing about the task or the program (T-474).
var errLoopInterrupted = errors.New("stopped by the interrupt")

const loopInterruptedCode = "interrupted"

// loopInterruptViolation names the interrupt as the reason a loop stopped. The
// cause tells SIGINT, SIGTERM, and SIGHUP apart.
func loopInterruptViolation(ctx context.Context, when string) MachineViolation {
	return MachineViolation{Code: loopInterruptedCode, Message: fmt.Sprintf("the loop was interrupted %s: %v", when, context.Cause(ctx))}
}

// loopStepInterruptViolation also keeps an error that says more than that the
// step was stopped, because nobody can tell whether the interrupt caused it.
func loopStepInterruptViolation(ctx context.Context, when string, err error) MachineViolation {
	violation := loopInterruptViolation(ctx, when)
	stopped := errors.Is(err, errLoopInterrupted) || err == context.Canceled
	if err != nil && (!stopped || errors.Is(err, errParallelProcessMayRemain) || errors.Is(err, errParallelRollback)) {
		violation.Message += "; the step ended with: " + err.Error()
	}
	return violation
}

func loopViolationReported(violations []MachineViolation, code string) bool {
	return slices.ContainsFunc(violations, func(violation MachineViolation) bool { return violation.Code == code })
}

// loopInterruptGrace is how long a failure waits for a pending interrupt.
const loopInterruptGrace = 100 * time.Millisecond

// loopFailureInterrupted reports whether an interrupt may have caused a failure.
// Ctrl-C signals the terminal's whole process group, so it also ends the Git
// command running at that moment, sometimes before this process has seen it.
func loopFailureInterrupted(ctx context.Context) bool {
	if ctx.Err() == nil && ctx.Done() != nil {
		select {
		case <-ctx.Done():
		case <-time.After(loopInterruptGrace):
		}
	}
	return ctx.Err() != nil
}

// loopInterruptRetries allows for someone who presses Ctrl-C more than once.
const loopInterruptRetries = 5

// retryInterrupted repeats a step that has to finish even though an interrupt may
// have ended one of its Git commands. A failure of its own is still there then.
func retryInterrupted(ctx context.Context, step func() error) (err error) {
	retryInterruptedUntil(ctx, func() bool {
		err = step()
		return err == nil
	})
	return err
}

// retryInterruptedUntil is retryInterrupted for a step that reports success
// without an error.
func retryInterruptedUntil(ctx context.Context, step func() bool) {
	succeeded := step()
	for range loopInterruptRetries {
		if succeeded || !loopFailureInterrupted(ctx) {
			return
		}
		succeeded = step()
	}
}

// rereadInterrupted is retryInterrupted for a read. The lost read would otherwise
// pass for evidence against a finished task.
func rereadInterrupted[T any](ctx context.Context, read func() (T, error)) (value T, err error) {
	err = retryInterrupted(ctx, func() (err error) {
		value, err = read()
		return err
	})
	return value, err
}

func (s *Service) rereadLoopGitSnapshot(ctx context.Context) (LoopGitSnapshot, error) {
	return rereadInterrupted(ctx, func() (LoopGitSnapshot, error) { return loopGitSnapshot(s.paths.WorktreeRoot, s.paths.GitDir) })
}

// rereadLoopHistory lists the commits from before to after, or reports that after
// does not descend from before. A killed read says the same.
func (s *Service) rereadLoopHistory(ctx context.Context, before, after string) (descendant bool, commits []string) {
	retryInterruptedUntil(ctx, func() bool {
		descendant, commits = loopDeliveryHistory(s.paths.WorktreeRoot, before, after)
		return descendant
	})
	return descendant, commits
}

// interrupt makes an interrupted loop end with the outcome the spec gives it.
func (d *LoopDiagnostic) interrupt(violation MachineViolation, nextAction string) {
	d.Outcome, d.NextAction = "child_failed", nextAction
	d.ProcessViolations = append(d.ProcessViolations, violation)
}

// interruptDelivered stops a sequential loop whose last task passed. The task
// keeps its outcome, and so does its check: checkErr says whether that finished.
func (d *LoopDiagnostic) interruptDelivered(ctx context.Context, checkErr error) {
	task := d.LastIteration.TaskID
	if checkErr == nil {
		d.interrupt(loopInterruptViolation(ctx, "after "+task+" was delivered"),
			task+" is delivered. Start a new loop invocation if work remains.")
		return
	}
	when := "before the check of " + task + " started"
	if d.LastIteration.Check != nil {
		when = "while the check of " + task + " ran"
	}
	d.interrupt(loopInterruptViolation(ctx, when),
		task+" is delivered, but its check did not finish. Inspect the repository and run the check yourself before another loop invocation.")
}

// interrupted reports whether the batch must stop for an interrupt, and records
// the first step that had to.
func (b *ParallelBatch) interrupted(ctx context.Context, when string, err error) bool {
	if ctx.Err() == nil && (err == nil || !loopFailureInterrupted(ctx)) {
		return false
	}
	if b.interrupt == nil {
		violation := loopStepInterruptViolation(ctx, when, err)
		b.interrupt = &violation
	}
	return true
}

// loopParallelFinishInterrupt reports a batch that an interrupt kept from
// publishing. Uncertain publication keeps its own advice.
func loopParallelFinishInterrupt(ctx context.Context, diagnostic *LoopDiagnostic, batch *ParallelBatch) {
	published := len(batch.Delivery.PublishedTasks) != 0
	if batch.interrupt == nil && (published || !batch.interrupted(ctx, "before the batch ended", nil)) {
		return
	}
	next := "The batch published nothing. Inspect what it left behind before another loop invocation."
	switch {
	case loopViolationReported(diagnostic.MutationViolations, "publish_interrupted"):
		next = diagnostic.NextAction
	case len(batch.Delivery.Operations) != 0:
		next = "Preserve receipts and reconcile what the review adapter already did before another invocation; do not retry uncertain operations."
	}
	diagnostic.interrupt(*batch.interrupt, next)
}

// parallelRejection marks a candidate that failed on its own, so that an
// interrupt arriving afterwards does not hide it.
type parallelRejection struct{ error }

func (e parallelRejection) Unwrap() error { return e.error }
