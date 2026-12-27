package taskrail

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
)

func (s *Service) finishParallelDelivery(ctx context.Context, snapshot LoopPreflightSnapshot, diagnostic *LoopDiagnostic, batch *ParallelBatch) {
	s.publishParallelBatch(ctx, snapshot, diagnostic, batch)
	for _, worker := range batch.Workers {
		if !slices.Contains(batch.Delivery.PublishedTasks, worker.Task.TaskID) {
			batch.Delivery.PendingTasks = append(batch.Delivery.PendingTasks, worker.Task.TaskID)
		}
	}
	// A completed or uncertain publication has already reported what it saw.
	if batch.Delivery.HeadAfter == nil && !loopViolationReported(diagnostic.MutationViolations, "publish_interrupted") {
		s.reportParallelSource(ctx, snapshot, diagnostic)
	}
	parallelOutcome(diagnostic, batch)
}

// publishParallelBatch fast-forwards the source to the attested head. An
// interrupt stops it up to the moment the fast-forward starts, and never after:
// from then on the source says what was published.
func (s *Service) publishParallelBatch(ctx context.Context, snapshot LoopPreflightSnapshot, diagnostic *LoopDiagnostic, batch *ParallelBatch) {
	if !batch.Integration.AggregatePass || batch.Integration.Head == nil {
		return
	}
	if !parallelAggregateAttested(batch.Integration) {
		diagnostic.MutationViolations = append(diagnostic.MutationViolations, parallelViolation("aggregate_unattested", "parallel publication requires a passing aggregate gate bound to the exact integration head"))
		return
	}
	if !s.parallelSourceUnchanged(ctx, snapshot, diagnostic, batch, "before publication") {
		return
	}
	if batch.Integration.Workspace == nil {
		diagnostic.MutationViolations = append(diagnostic.MutationViolations, parallelViolation("publish_failed", "integration workspace is unavailable"))
		return
	}
	if output, err := exec.Command("git", "-C", s.paths.WorktreeRoot, "fetch", "--no-tags", "--no-write-fetch-head", parallelFileURL(*batch.Integration.Workspace), *batch.Integration.Head).CombinedOutput(); err != nil {
		batch.refusePublication(ctx, diagnostic, fmt.Errorf("fetch integration head: %w: %s", err, strings.TrimSpace(string(output))))
		return
	}
	if testHookParallelPublishAfterFetch != nil {
		testHookParallelPublishAfterFetch()
	}
	untracked, err := s.sourceUntracked(ctx)
	if err != nil {
		batch.refusePublication(ctx, diagnostic, err)
		return
	}
	if !s.parallelSourceUnchanged(ctx, snapshot, diagnostic, batch, "after the fetch for publication") {
		return
	}
	if err := s.refuseUntrackedLoss(ctx, untracked, snapshot.Git().Head, *batch.Integration.Head); err != nil {
		batch.refusePublication(ctx, diagnostic, err)
		return
	}
	if testHookParallelPublishBeforeFastForward != nil {
		if err := testHookParallelPublishBeforeFastForward(); err != nil {
			s.parallelPublicationFailure(ctx, snapshot, diagnostic, batch, err)
			return
		}
	}
	if batch.interrupted(ctx, "before publication", nil) {
		return
	}
	// Files that appeared since the check above need Git's own refusal (T-553).
	if output, err := exec.Command("git", "-C", s.paths.WorktreeRoot, "merge", "--ff-only", "--no-overwrite-ignore", *batch.Integration.Head).CombinedOutput(); err != nil {
		s.parallelPublicationFailure(ctx, snapshot, diagnostic, batch, fmt.Errorf("fast-forward: %w: %s", err, strings.TrimSpace(string(output))))
		return
	}
	if testHookParallelPublishAfterFastForward != nil {
		if err := testHookParallelPublishAfterFastForward(); err != nil {
			s.parallelPublicationFailure(ctx, snapshot, diagnostic, batch, err)
			return
		}
	}
	git, gitErr := s.rereadLoopGitSnapshot(ctx)
	if gitErr != nil || git.Head != *batch.Integration.Head || git.Ref != snapshot.Git().Ref || !s.onlyUnhidden(ctx, git.Status, untracked) {
		if gitErr == nil {
			diagnostic.Git = s.observedLoopGitDiagnostic(ctx, snapshot, git)
		}
		s.parallelPublicationFailure(ctx, snapshot, diagnostic, batch, errors.New("fast-forward postflight did not prove the exact clean target head"))
		return
	}
	head := *batch.Integration.Head
	batch.Delivery.HeadAfter = &head
	for _, worker := range batch.Workers {
		if worker.Integrated {
			batch.Delivery.PublishedTasks = append(batch.Delivery.PublishedTasks, worker.Task.TaskID)
		}
	}
	diagnostic.Git = LoopGitDiagnostic{Ref: snapshot.Git().Ref, HeadBefore: snapshot.Git().Head, HeadAfter: head, Clean: git.Clean, Descendant: true, Commits: parallelIntegratedCommits(batch.Workers)}
}

// refusePublication reports why publication stopped before it touched the source.
func (b *ParallelBatch) refusePublication(ctx context.Context, diagnostic *LoopDiagnostic, err error) {
	if !b.interrupted(ctx, "before publication", err) {
		diagnostic.MutationViolations = append(diagnostic.MutationViolations, parallelViolation("publish_failed", err.Error()))
	}
}

// parallelSourceUnchanged also refuses publication after an interrupt, which can
// make the observation itself fail.
func (s *Service) parallelSourceUnchanged(ctx context.Context, snapshot LoopPreflightSnapshot, diagnostic *LoopDiagnostic, batch *ParallelBatch, when string) bool {
	source := s.observeParallelSource(ctx, snapshot)
	err := source.err()
	if err == nil && !source.unchanged() {
		err = errors.New("the source repository changed")
	}
	unchanged := err == nil
	if batch.interrupted(ctx, "before publication", err) {
		// The last look repeats a read that the interrupt may have ended.
		unchanged, source.unread = false, nil
	}
	if !source.unchanged() {
		s.recordParallelSource(ctx, snapshot, diagnostic, source, when)
	}
	return unchanged
}

func parallelAggregateAttested(integration ParallelIntegration) bool {
	if !integration.AggregatePass || integration.Head == nil {
		return false
	}
	if integration.Check == nil || integration.Check.Head != *integration.Head || !loopCheckPassed(integration.Check.Evidence) {
		return false
	}
	for _, child := range integration.Children {
		if child.Role == "aggregate_gate" && child.Outcome == "pass" && child.BoundHead == *integration.Head {
			return true
		}
	}
	return false
}

func (s *Service) parallelPublicationFailure(ctx context.Context, snapshot LoopPreflightSnapshot, diagnostic *LoopDiagnostic, batch *ParallelBatch, err error) {
	var source parallelSource
	retryInterruptedUntil(ctx, func() bool {
		source = s.observeParallelSource(ctx, snapshot) // has already retried a failed read
		s.recordParallelSourceGit(ctx, snapshot, diagnostic, source, "after publication had begun")
		return source.unchanged() || len(source.unread) != 0
	})
	if !source.unchanged() {
		if loopFailureInterrupted(ctx) {
			batch.interrupted(ctx, "during publication", nil)
		}
		diagnostic.MutationViolations = append(diagnostic.MutationViolations, parallelViolation("publish_interrupted", err.Error()))
		diagnostic.NextAction = "Do not retry. Inspect the source branch, index, and worktree; preserve source drift and recover manually before a new invocation."
		return
	}
	if !batch.interrupted(ctx, "during publication, which left the source unchanged", err) {
		diagnostic.MutationViolations = append(diagnostic.MutationViolations, parallelViolation("publish_failed", err.Error()))
	}
}

func parallelIntegratedCommits(workers []ParallelWorker) []string {
	commits := make([]string, 0, len(workers))
	for _, worker := range workers {
		if worker.IntegratedCommit != nil {
			commits = append(commits, *worker.IntegratedCommit)
		}
	}
	return commits
}

func parallelOutcome(diagnostic *LoopDiagnostic, batch *ParallelBatch) {
	nextAction := diagnostic.NextAction
	if len(batch.Delivery.PublishedTasks) == len(batch.Workers) && len(batch.Workers) != 0 &&
		batch.Delivery.HeadAfter != nil && batch.Integration.AggregatePass {
		diagnostic.Outcome = "batch_pass"
		if nextAction == "" {
			diagnostic.NextAction = "All selected parallel tasks were integrated and published."
		}
		return
	}
	if len(batch.Delivery.PublishedTasks) != 0 {
		diagnostic.Outcome = "batch_partial"
		if nextAction == "" {
			diagnostic.NextAction = "Inspect retained failed worker or integration workspaces before a new invocation."
		}
		return
	}
	diagnostic.Outcome = "batch_failed"
	if nextAction == "" {
		diagnostic.NextAction = "Inspect failed worker and integration diagnostics before a new invocation."
	}
}
