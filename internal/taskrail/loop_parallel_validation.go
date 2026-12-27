package taskrail

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
)

// prepareParallelCandidateCommit reprojects state over the replayed candidate,
// then requires both the worktree and the tree about to be committed to be valid
// repositories: state is projected from the first, and operators receive the
// second. Repair cannot decide that: it reports remaining violations without
// failing.
func prepareParallelCandidateCommit(root string) (*Service, error) {
	service, err := NewService(root)
	if err != nil {
		return nil, fmt.Errorf("open integration repository: %w", err)
	}
	if _, err := service.Repair(RepairInput{Apply: true}); err != nil {
		return nil, fmt.Errorf("reproject integration state: %w", err)
	}
	if err := requireValidParallelRepository(service); err != nil {
		return nil, err
	}
	if output, err := exec.Command("git", "--literal-pathspecs", "-C", root, "add", "--", service.paths.StateFile).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("stage reprojected integration state: %w: %s", err, strings.TrimSpace(string(output)))
	}
	if err := requireStagedParallelInputs(service); err != nil {
		return nil, err
	}
	return service, validateParallelCandidateTree(service)
}

func parallelInputPaths(paths Paths) []string {
	return []string{paths.SpecsDir, paths.PlanningDir, paths.ConfigFile}
}

// requireStagedParallelInputs rejects planning inputs that the commit would not
// contain, because Repair projected state from the worktree. Reading the index's
// own tree back first drops flags such as skip-worktree, which hide edits from
// ls-files. Other child output may stay unstaged (T-425), as may untracked
// producer-local artifacts.
func requireStagedParallelInputs(service *Service) error {
	paths := service.paths
	tree, err := gitCommand(paths.WorktreeRoot, "write-tree")
	if err != nil {
		return fmt.Errorf("write candidate tree: %w", err)
	}
	if _, err := gitCommand(paths.WorktreeRoot, "read-tree", strings.TrimSpace(tree)); err != nil {
		return fmt.Errorf("read candidate tree: %w", err)
	}
	list := func(kind string) ([]string, error) {
		args := append([]string{"--literal-pathspecs", "ls-files", "-z", kind, "--"}, parallelInputPaths(paths)...)
		output, err := gitCommand(paths.WorktreeRoot, args...)
		if err != nil {
			return nil, fmt.Errorf("compare planning inputs with the candidate tree: %w", err)
		}
		return strings.FieldsFunc(output, func(r rune) bool { return r == 0 }), nil
	}
	unstaged, err := list("--modified")
	if err != nil {
		return err
	}
	untracked, err := list("--others")
	if err != nil {
		return err
	}
	artifacts := filepath.ToSlash(relPath(paths.WorktreeRoot, paths.ArtifactsDir)) + "/"
	for _, file := range untracked {
		if !strings.HasPrefix(file, artifacts) {
			unstaged = append(unstaged, file)
		}
	}
	if len(unstaged) != 0 {
		return parallelRejection{fmt.Errorf("planning inputs are not staged: %s", strings.Join(unstaged, ", "))}
	}
	return nil
}

// validateParallelCandidateTree validates an export of the index. The worktree
// can satisfy the validator with bytes no commit carries, such as files inside
// a nested repository.
func validateParallelCandidateTree(service *Service) error {
	root := service.paths.WorktreeRoot
	// MkdirTemp appends at most 10 digits, so the name is never longer than the
	// clone's own "integration". Windows Git limits path length, and any path
	// that fits in the clone must also fit here (T-427).
	export, err := os.MkdirTemp(filepath.Dir(root), "c")
	if err != nil {
		return fmt.Errorf("create candidate export: %w", err)
	}
	defer func() { _ = os.RemoveAll(export) }()
	// Its own repository keeps path discovery from finding an enclosing one.
	if output, err := exec.Command("git", "init", "--quiet", export).CombinedOutput(); err != nil {
		return fmt.Errorf("initialize candidate export: %w: %s", err, strings.TrimSpace(string(output)))
	}
	args := append([]string{"--literal-pathspecs", "ls-files", "-z", "--"}, parallelInputPaths(service.paths)...)
	files, err := gitCommand(root, args...)
	if err != nil {
		return fmt.Errorf("list candidate tree: %w", err)
	}
	// With the export as worktree, Git takes attributes from the index instead of
	// from an uncommitted .gitattributes in the clone.
	checkout := exec.Command("git", "-C", export, "--git-dir="+service.paths.GitDir, "--work-tree="+export, "checkout-index", "-z", "--stdin")
	checkout.Stdin = strings.NewReader(files)
	if output, err := checkout.CombinedOutput(); err != nil {
		return fmt.Errorf("export candidate tree: %w: %s", err, strings.TrimSpace(string(output)))
	}
	candidate, err := NewService(export)
	if err != nil {
		return fmt.Errorf("open candidate export: %w", err)
	}
	if err := requireValidParallelRepository(candidate); err != nil {
		return fmt.Errorf("candidate tree to commit: %w", err)
	}
	return nil
}

// requireValidParallelRepository ignores the ignore rules of this machine: they can match the
// marker, which is untracked in a candidate export, and a commit has it anyway.
func requireValidParallelRepository(service *Service) error {
	validation, err := service.validatePlan()
	if err != nil {
		return fmt.Errorf("validate integration repository: %w", err)
	}
	if !validation.Valid {
		return parallelRejection{fmt.Errorf("repository validation failed: %s", strings.Join(validation.Violations.Messages(), "; "))}
	}
	return nil
}

// parallelAggregateBaseline observes the final integration head before the
// aggregate child runs; any failure here means the child must not launch.
func parallelAggregateBaseline(root string) (*Service, loopCheckSnapshot, error) {
	service, err := NewService(root)
	if err != nil {
		return nil, loopCheckSnapshot{}, fmt.Errorf("open integration repository: %w", err)
	}
	before, err := service.loopCheckSnapshot()
	if err != nil {
		return nil, loopCheckSnapshot{}, fmt.Errorf("snapshot integration repository: %w", err)
	}
	return service, before, requireValidParallelRepository(service)
}

// runParallelAggregateChild gates the final integration head. A rejection
// discards every accepted candidate, so it always says why (T-427).
func (s *Service) runParallelAggregateChild(ctx context.Context, invocation LoopInvocation, snapshot LoopPreflightSnapshot, clone *parallelIntegrationClone, batch *ParallelBatch, stdout, stderr io.Writer) (bool, []MachineViolation) {
	if testHookBeforeParallelAggregate != nil {
		testHookBeforeParallelAggregate()
	}
	reject := func(code, message string) (bool, []MachineViolation) {
		return false, []MachineViolation{parallelViolation(code, message)}
	}
	// stop is for errors that an interrupt can cause.
	stop := func(when, prefix string, err error) (bool, []MachineViolation) {
		if batch.interrupted(ctx, when, err) {
			return false, nil
		}
		return reject("integration_failed", prefix+err.Error())
	}
	service, before, err := parallelAggregateBaseline(clone.root)
	if err != nil {
		return stop("before the aggregate child started", "aggregate pre-check: ", err)
	}
	head := before.Git.Head
	binding := parallelIntegrationBinding{role: "aggregate_gate", boundHead: head, affectedChecks: []string{"aggregate_validation"}}
	child, childErr := s.runParallelIntegrationChild(ctx, invocation, snapshot, clone.root, nil, binding, stdout, stderr)
	if child != nil {
		batch.Integration.Children = append(batch.Integration.Children, *child)
	}
	after, afterErr := rereadInterrupted(ctx, service.loopCheckSnapshot)
	aggregateStep := "while the aggregate child ran"
	if child == nil {
		aggregateStep = "before the aggregate child started"
	}
	if errors.Is(childErr, errLoopInterrupted) {
		batch.interrupted(ctx, aggregateStep, childErr)
	}
	switch {
	case errors.Is(childErr, errLoopGitConfigChanged), childErr == nil && !reflect.DeepEqual(before.GitConfig, after.GitConfig):
		return reject("git_config_changed", "parallel aggregate child changed Git configuration")
	case childErr != nil:
		return stop(aggregateStep, "aggregate child: ", childErr)
	case afterErr != nil:
		return reject("integration_failed", "snapshot after aggregate child: "+afterErr.Error())
	case !reflect.DeepEqual(before.Inputs, after.Inputs) || !reflect.DeepEqual(before.Git, after.Git) || before.Worktree != after.Worktree:
		return reject("integration_failed", "aggregate child changed repository inputs, Git state, or worktree content")
	case child.Outcome != "pass":
		return reject("integration_failed", "aggregate child did not pass on "+head)
	}
	batch.Integration.Head = &head
	if snapshot.check == nil {
		return true, nil
	}
	// The check judges a clone the aggregate child never touched, and publication
	// reads one the check never touched.
	if err := clone.rebuild(); err != nil {
		return stop("before the final check started", "before the final check: ", err)
	}
	evidence, err := service.runLoopCheck(ctx, snapshot)
	if evidence == nil {
		return stop("before the final check started", "final check: ", err)
	}
	batch.Integration.Check = &ParallelCheck{Head: head, Evidence: *evidence}
	if errors.Is(err, errLoopCheckFailed) {
		return reject("integration_failed", "final check failed on "+head)
	}
	if err != nil {
		return stop("while the final check ran", "final check: ", err)
	}
	if err := clone.rebuild(); err != nil {
		return stop("after the final check", "after the final check: ", err)
	}
	checked, err := rereadInterrupted(ctx, service.loopCheckSnapshot)
	if err != nil {
		return reject("integration_failed", "snapshot after final check: "+err.Error())
	}
	batch.Integration.checked = &checked
	return true, nil
}
