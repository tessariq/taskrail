package taskrail

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"

	"github.com/tessariq/taskrail/internal/repolock"
)

// loopParallelRunWorkers assigns each frontier task its own workspace under
// root and runs every worker concurrently. Once all have finished, it returns how
// many launched a child that reached postflight.
func (s *Service) loopParallelRunWorkers(ctx context.Context, invocation LoopInvocation, plan ParallelPlan, maximum int, source LoopPreflightSnapshot, root string, batch *ParallelBatch, stdout, stderr io.Writer) int {
	for i, item := range plan.Frontier {
		workspace := filepath.Join(root, fmt.Sprintf("worker-%02d", item.Rank))
		value := workspace
		batch.Workers[i] = ParallelWorker{Rank: item.Rank, Task: item.Task, Outcome: "child_failed", Workspace: &value, Violations: []MachineViolation{}}
	}
	var wait sync.WaitGroup
	for i := range batch.Workers {
		wait.Add(1)
		go func(i int) {
			defer wait.Done()
			batch.Workers[i] = s.runParallelWorker(ctx, invocation, plan, maximum, source, batch.Workers[i], stdout, stderr)
		}(i)
	}
	wait.Wait()
	completed := 0
	for _, worker := range batch.Workers {
		completed += worker.completed
	}
	return completed
}

func (s *Service) runParallelWorker(ctx context.Context, invocation LoopInvocation, plan ParallelPlan, maximum int, source LoopPreflightSnapshot, worker ParallelWorker, stdout, stderr io.Writer) ParallelWorker {
	if worker.Workspace == nil {
		worker.Violations = append(worker.Violations, parallelViolation("workspace_missing", "worker workspace is missing"))
		return worker
	}
	if ctx.Err() != nil {
		return worker.notStarted(ctx, loopInterruptedCode, ctx.Err())
	}
	depth := 0
	if plan.Workspace.CloneDepth != nil {
		depth = *plan.Workspace.CloneDepth
	}
	if err := parallelClone(s.paths.WorktreeRoot, *worker.Workspace, plan.BaseRef, plan.BaseHead, depth); err != nil {
		return worker.notStarted(ctx, "clone_failed", err)
	}
	service, err := NewService(*worker.Workspace)
	if err != nil {
		return worker.notStarted(ctx, "worker_preflight_failed", err)
	}
	cloneInvocation := invocation
	cloneInvocation.Parallel = 1
	cloneInvocation.WorkspaceRootSet, cloneInvocation.CloneDepthSet, cloneInvocation.KeepWorkspacesSet = false, false, false
	cloneInvocation.DeliverySet, cloneInvocation.ReviewAdapterSet = false, false
	cloneInvocation.Delivery, cloneInvocation.ReviewAdapter = "local", ""
	cloneInvocation.ReviewProtocol, cloneInvocation.ReviewProtocolSet = "", false
	if source.prompt.source == "builtin" {
		cloneInvocation.AllowPromptOverrideSHA256, cloneInvocation.AllowPromptOverrideSet = "", false
	}
	snapshot, err := service.LoopPreflight(cloneInvocation)
	if err != nil {
		return worker.notStarted(ctx, "worker_preflight_failed", err)
	}
	// The clone has only committed files, so it may resolve another prompt.
	snapshot.prompt = source.prompt
	// The child of another worker may already have changed the global ignore file. A
	// conditional include of the user can give the clone another one.
	if snapshot.ignored.globalFile == source.ignored.globalFile {
		snapshot.ignored.globalRules = source.ignored.globalRules
	}
	ownership, err := service.beginLoopOwnership(ctx)
	if err != nil {
		return worker.notStarted(ctx, "worker_lock_failed", err)
	}
	sequence := &repolock.FollowupSequence{Maximum: maximum, Width: len(plan.Frontier), Rank: worker.Rank}
	iteration, completed, mutation, process := service.runLoopIterationTo(ctx, snapshot, ownership, worker.Task, stdout, stderr, sequence)
	for _, violation := range ownership.close() {
		mutation = append(mutation, parallelViolation("worker_cleanup_failed", violation.Message))
	}
	worker.Outcome, worker.Child, worker.Iteration, worker.completed = iteration.Outcome, iteration.Child, &iteration, completed
	worker.Violations = append(worker.Violations, mutation...)
	worker.Violations = append(worker.Violations, process...)
	if worker.Outcome != "completed_pass" || len(worker.Violations) != 0 {
		return worker
	}
	head, err := rereadInterrupted(ctx, func() (string, error) { return gitCommand(*worker.Workspace, "rev-parse", "HEAD") })
	if err != nil || strings.TrimSpace(head) == plan.BaseHead {
		worker.Outcome = "invalid_postflight"
		worker.Violations = append(worker.Violations, parallelViolation("candidate_missing", "worker did not produce a direct candidate commit"))
		return worker
	}
	head = strings.TrimSpace(head)
	worker.CandidateHead, worker.CandidateCommit = &head, &head
	return worker
}

// notStarted reports why a worker launched no child.
func (w ParallelWorker) notStarted(ctx context.Context, code string, err error) ParallelWorker {
	violation := parallelViolation(code, err.Error())
	if loopFailureInterrupted(ctx) {
		violation = loopStepInterruptViolation(ctx, "before the child for "+w.Task.TaskID+" started", err)
		if !dirExists(*w.Workspace) {
			w.Workspace = nil
		}
	}
	w.Violations = append(w.Violations, violation)
	return w
}
