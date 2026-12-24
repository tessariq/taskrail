package taskrail

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// errParallelProcessMayRemain stops the batch: a process that outlived its child
// may still write to the shared integration clone, so no rollback there can be
// trusted (T-431, T-461).
var errParallelProcessMayRemain = errors.New("a process may still be writing to the integration clone")

var errParallelRollback = errors.New("integration rollback could not be verified")

// recordParallelIntegrationFailure records why a candidate was not integrated.
// It returns the batch violations and whether the batch must stop.
func recordParallelIntegrationFailure(worker *ParallelWorker, err error) ([]MachineViolation, bool) {
	batch := []MachineViolation{}
	mayRemain := errors.Is(err, errParallelProcessMayRemain)
	if errors.Is(err, errLoopGitConfigChanged) {
		violation := parallelViolation("git_config_changed", "parallel integration child changed Git configuration")
		worker.Violations = append(worker.Violations, violation)
		batch = append(batch, violation)
		if !mayRemain {
			// The rebuilt clone would drop the change, but a child that redirects
			// Git is not trusted with another candidate.
			worker.Outcome = "invalid_postflight"
			return batch, true
		}
	}
	worker.Outcome = "integration_failed"
	worker.Violations = append(worker.Violations, parallelViolation("integration_failed", err.Error()))
	if mayRemain {
		batch = append(batch, parallelViolation("integration_failed", "batch stopped: "+err.Error()))
	}
	if parallelCheckMutated(worker) {
		// runLoopCheck records either a mutation or missing snapshots, never both.
		if evidence := worker.Check.Evidence.MutationViolations[0]; evidence.Code != "check_mutation" {
			return append(batch, parallelViolation("integration_failed", "batch stopped: "+evidence.Message)), true
		}
		// A check must be read-only. One that is not cannot judge another
		// candidate, even in a rebuilt clone.
		return append(batch, parallelViolation("check_mutation", "integration check mutated repository state; batch stopped after rollback")), true
	}
	switch {
	case mayRemain:
		return batch, true
	case errors.Is(err, errParallelRebuild):
		return append(batch, parallelViolation("integration_failed", "batch stopped: "+err.Error())), true
	case errors.Is(err, errParallelRollback):
		return append(batch, parallelViolation("integration_failed", "batch stopped: "+errParallelRollback.Error())), true
	}
	return batch, false
}

// parallelCheckMutated also covers a check whose snapshots are missing, since
// nothing then proves that it changed nothing.
func parallelCheckMutated(worker *ParallelWorker) bool {
	return worker.Check != nil && len(worker.Check.Evidence.MutationViolations) != 0
}

// loopParallelRollbackIntegration returns the clone to its bound head. Any
// difference Git still reports, ignored files included, escalates the failure
// and stops the batch (T-427). Git state it cannot see never reaches the next
// candidate, which starts from a rebuilt clone (T-462).
func loopParallelRollbackIntegration(ctx context.Context, root, head string, worker *ParallelWorker, child *ParallelIntegrationChild, resultErr error) error {
	if child != nil {
		child.Outcome = "fail"
	}
	// A mutating check or a remaining process stops the batch anyway, so the
	// untracked files it wrote stay as evidence. What an interrupted check had not
	// cleaned up yet is no such evidence.
	keepUntracked := parallelCheckMutated(worker) && !errors.Is(resultErr, errLoopInterrupted) || errors.Is(resultErr, errParallelProcessMayRemain)
	if err := retryInterrupted(ctx, func() error { return restoreParallelClone(root, head, keepUntracked) }); err != nil {
		return fmt.Errorf("%w: %w: %w", errParallelRollback, err, resultErr)
	}
	return resultErr
}

func restoreParallelClone(root, head string, keepUntracked bool) error {
	gitDir := filepath.Join(root, ".git")
	// A child may have replaced either path with a link or a gitfile, which the
	// destructive commands below would follow out of the clone.
	for _, dir := range []string{root, gitDir} {
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			return fmt.Errorf("%s is no longer a directory", dir)
		}
	}
	if _, err := os.Lstat(filepath.Join(gitDir, "commondir")); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%s now shares another repository", gitDir)
	}
	// Explicit paths override a core.worktree the child may have set. Submodule
	// recursion would fail as in populate.
	restore := func(args ...string) {
		pinned := []string{"-C", root, "--git-dir=" + gitDir, "--work-tree=" + root, "-c", "submodule.recurse=false"}
		_ = exec.Command("git", append(pinned, args...)...).Run()
	}
	restore("cherry-pick", "--abort")
	var emptyErr error
	if !keepUntracked {
		emptyErr = emptyParallelClone(root, gitDir)
	}
	restore("reset", "--hard", head)
	if emptyErr != nil {
		return emptyErr
	}
	observed, err := gitCommand(root, "rev-parse", "HEAD")
	if err != nil || strings.TrimSpace(observed) != head {
		return fmt.Errorf("integration head is not %s", head)
	}
	status, err := gitCommand(root, "status", "--porcelain=v1", "--untracked-files=all", "--ignored")
	if err != nil {
		return fmt.Errorf("read integration status: %w", err)
	}
	if leftover, _, _ := strings.Cut(strings.TrimSpace(status), "\n"); leftover != "" {
		return fmt.Errorf("first leftover is %q", leftover)
	}
	return nil
}

// emptyParallelClone removes the worktree and index so that a reset rebuilds
// both. Git clean and status overlook files in submodule directories, special
// files, and edits flagged skip-worktree, which would pass for a clean rollback.
func emptyParallelClone(root, gitDir string) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return fmt.Errorf("list integration clone: %w", err)
	}
	for _, entry := range entries {
		if entry.Name() == ".git" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(root, entry.Name())); err != nil {
			return fmt.Errorf("empty integration clone: %w", err)
		}
	}
	if err := os.Remove(filepath.Join(gitDir, "index")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("empty integration index: %w", err)
	}
	return nil
}
