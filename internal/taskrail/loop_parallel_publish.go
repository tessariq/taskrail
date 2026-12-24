package taskrail

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"reflect"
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
	if !s.parallelSourceUnchanged(ctx, snapshot, diagnostic, batch, "source repository changed before parallel publication") {
		return
	}
	if batch.Integration.Workspace == nil {
		diagnostic.MutationViolations = append(diagnostic.MutationViolations, parallelViolation("publish_failed", "integration workspace is unavailable"))
		return
	}
	if output, err := exec.Command("git", "-C", s.paths.WorktreeRoot, "fetch", "--no-tags", "--no-write-fetch-head", parallelFileURL(*batch.Integration.Workspace), *batch.Integration.Head).CombinedOutput(); err != nil {
		err = fmt.Errorf("fetch integration head: %w: %s", err, strings.TrimSpace(string(output)))
		if !batch.interrupted(ctx, "before publication", err) {
			diagnostic.MutationViolations = append(diagnostic.MutationViolations, parallelViolation("publish_failed", err.Error()))
		}
		return
	}
	if testHookParallelPublishAfterFetch != nil {
		testHookParallelPublishAfterFetch()
	}
	if !s.parallelSourceUnchanged(ctx, snapshot, diagnostic, batch, "source repository changed after fetch and before parallel publication") {
		return
	}
	if testHookParallelPublishBeforeFastForward != nil {
		if err := testHookParallelPublishBeforeFastForward(); err != nil {
			s.parallelPublicationFailure(ctx, snapshot, diagnostic, batch, err)
			return
		}
	}
	if output, err := exec.Command("git", "-C", s.paths.WorktreeRoot, "merge", "--ff-only", *batch.Integration.Head).CombinedOutput(); err != nil {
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
	if gitErr != nil || git.Head != *batch.Integration.Head || git.Ref != snapshot.Git().Ref || !git.Clean {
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
	diagnostic.Git = LoopGitDiagnostic{Ref: snapshot.Git().Ref, HeadBefore: snapshot.Git().Head, HeadAfter: head, Clean: true, Descendant: true, Commits: parallelIntegratedCommits(batch.Workers)}
}

// parallelSourceUnchanged also refuses publication after an interrupt, which can
// make the observation itself fail.
func (s *Service) parallelSourceUnchanged(ctx context.Context, snapshot LoopPreflightSnapshot, diagnostic *LoopDiagnostic, batch *ParallelBatch, drift string) bool {
	git, matches := s.parallelSourceObservation(snapshot)
	var err error
	if !matches {
		err = errors.New("the source repository could not be confirmed unchanged")
	}
	if batch.interrupted(ctx, "before publication", err) {
		return false
	}
	if !matches {
		s.parallelObservedGitDiagnostic(ctx, snapshot, diagnostic, git)
		diagnostic.MutationViolations = append(diagnostic.MutationViolations, parallelViolation("source_drift", drift))
	}
	return matches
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

func (s *Service) parallelSourceObservation(snapshot LoopPreflightSnapshot) (LoopGitSnapshot, bool) {
	inputs, inputErr := loopInputBytes(s.paths)
	git, gitErr := loopGitSnapshot(s.paths.WorktreeRoot, s.paths.GitDir)
	configs, configErr := loopGitConfigSnapshot(s.paths.GitDir, s.paths.GitCommonDir)
	matches := inputErr == nil && gitErr == nil && configErr == nil && reflect.DeepEqual(inputs, snapshot.Inputs()) &&
		reflect.DeepEqual(git, snapshot.Git()) && reflect.DeepEqual(configs, snapshot.GitConfig())
	return git, matches
}

func (s *Service) parallelPublicationFailure(ctx context.Context, snapshot LoopPreflightSnapshot, diagnostic *LoopDiagnostic, batch *ParallelBatch, err error) {
	var git LoopGitSnapshot
	var matches bool
	retryInterruptedUntil(ctx, func() bool {
		git, matches = s.parallelSourceObservation(snapshot)
		return matches
	})
	s.parallelObservedGitDiagnostic(ctx, snapshot, diagnostic, git)
	if !matches {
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

func (s *Service) parallelObservedGitDiagnostic(ctx context.Context, snapshot LoopPreflightSnapshot, diagnostic *LoopDiagnostic, git LoopGitSnapshot) {
	if git.Head == "" {
		return
	}
	ref := git.Ref
	if git.Detached { // name the frozen ref, as sequential diagnostics do
		ref = snapshot.Git().Ref
	}
	descendant, commits := s.rereadLoopHistory(ctx, snapshot.Git().Head, git.Head)
	diagnostic.Git = LoopGitDiagnostic{Ref: ref, HeadBefore: snapshot.Git().Head, HeadAfter: git.Head, Clean: git.Clean, Descendant: descendant, Commits: commits}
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
