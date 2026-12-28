package taskrail

import (
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// parallelReplayedPlan holds the plan as Git merged it when a replay stopped at
// a conflict: the plan of the evolving head with the changes of one worker. A
// conflict child must hand back exactly this, except for STATE.md (T-583). It
// covers the inputs that loopInputBytes freezes for a worker.
type parallelReplayedPlan struct {
	worktree string
	roots    []string
	state    string
	entries  map[string]string // path to "mode object"
}

// readParallelReplayedPlan runs before the conflict child, which could otherwise
// point planning_dir or specs_dir elsewhere by editing the config.
func readParallelReplayedPlan(service *Service) (parallelReplayedPlan, error) {
	paths := service.paths
	plan := parallelReplayedPlan{worktree: paths.WorktreeRoot, state: service.reportedStatePath()}
	for _, root := range append(parallelInputPaths(paths), paths.PromptsDir) {
		plan.roots = append(plan.roots, filepath.ToSlash(relPath(paths.WorktreeRoot, root)))
	}
	conflicts, err := parallelConflictedFiles(paths.WorktreeRoot)
	if err != nil {
		return plan, err
	}
	// Postflight limits a worker to its own task and follow-ups, so this needs a
	// coincidence, such as Git taking a follow-up for a renamed product file. No
	// child may decide what the plan says, so none is started.
	conflicts = slices.DeleteFunc(conflicts, func(file string) bool { return !plan.contains(file) })
	if len(conflicts) != 0 {
		return plan, parallelRejection{fmt.Errorf("the replayed commit conflicts in planning files, specs, prompts, or config, which a conflict child may not resolve: %s", strings.Join(conflicts, ", "))}
	}
	plan.entries, err = plan.indexEntries()
	return plan, err
}

// contains ignores letter case and Unicode normalization, as filesystems of macOS
// and Windows can, where Planning/tasks is the planning directory too.
func (p parallelReplayedPlan) contains(file string) bool {
	parts := strings.Split(file, "/")
	return slices.ContainsFunc(p.roots, func(root string) bool {
		depth := strings.Count(root, "/") + 1
		return len(parts) >= depth && samePortableName(strings.Join(parts[:depth], "/"), root)
	})
}

func (p parallelReplayedPlan) indexEntries() (map[string]string, error) {
	output, err := gitCommand(p.worktree, "ls-files", "-z", "--stage")
	if err != nil {
		return nil, fmt.Errorf("read the plan of the integration clone: %w", err)
	}
	entries := map[string]string{}
	for _, line := range strings.Split(output, "\x00") {
		if entry, file, found := strings.Cut(line, "\t"); found && file != p.state && p.contains(file) {
			entries[file] = strings.TrimSuffix(entry, " 0")
		}
	}
	return entries, nil
}

// requireUnchanged rejects a resolution that lost or changed anything in the
// plan. STATE.md is a projection, so it starts from the evolving head again.
func (p parallelReplayedPlan) requireUnchanged() error {
	after, err := p.indexEntries()
	if err != nil {
		return err
	}
	files := maps.Clone(p.entries)
	maps.Copy(files, after)
	var changed []string
	for _, file := range slices.Sorted(maps.Keys(files)) {
		same, err := p.sameEntry(p.entries[file], after[file])
		if err != nil {
			return fmt.Errorf("compare %s with the replayed plan: %w", file, err)
		}
		if !same {
			changed = append(changed, file)
		}
	}
	if len(changed) != 0 {
		return parallelRejection{fmt.Errorf("a conflict child must leave planning files, specs, prompts, and config as the replay produced them, but it changed: %s", strings.Join(changed, ", "))}
	}
	// A replace ref that the child left would put other content into the file.
	if output, err := exec.Command("git", "--no-replace-objects", "--literal-pathspecs", "-C", p.worktree, "checkout", "HEAD", "--", p.state).CombinedOutput(); err != nil {
		return fmt.Errorf("restore aggregate state: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

// sameEntry accepts other line endings of a text, because Git attributes can
// make a plain git add convert a file that the child never edited.
func (p parallelReplayedPlan) sameEntry(before, after string) (bool, error) {
	if before == after {
		return true, nil
	}
	mode, object, _ := strings.Cut(before, " ")
	otherMode, otherObject, _ := strings.Cut(after, " ")
	if mode != otherMode || !strings.HasPrefix(mode, "100") {
		return false, nil
	}
	texts := [2]string{}
	for i, id := range []string{object, otherObject} {
		// As above, a replace ref would show other content.
		text, err := gitCommand(p.worktree, "--no-replace-objects", "cat-file", "blob", id)
		if err != nil {
			return false, err
		}
		if strings.Contains(text, "\x00") {
			return false, nil
		}
		texts[i] = strings.ReplaceAll(text, "\r\n", "\n")
	}
	return texts[0] == texts[1], nil
}

// parallelConflictedFiles reads NUL-separated names, because Git quotes names
// that are not ASCII and a planning directory may contain spaces.
func parallelConflictedFiles(root string) ([]string, error) {
	output, err := gitCommand(root, "diff", "--name-only", "-z", "--diff-filter=U")
	if err != nil {
		return nil, fmt.Errorf("list replay conflicts: %w", err)
	}
	return strings.FieldsFunc(output, func(r rune) bool { return r == 0 }), nil
}

// prepareParallelSemanticConflict settles STATE.md, so that no child is asked to
// resolve the generated projection.
func prepareParallelSemanticConflict(root string) (*Service, error) {
	service, err := NewService(root)
	if err != nil {
		return nil, err
	}
	state := service.reportedStatePath()
	conflicts, err := parallelConflictedFiles(root)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(conflicts, state) {
		return service, nil
	}
	return service, takeParallelHeadState(root, state)
}

// repairParallelStateConflict accepts only the generated aggregate projection;
// task and product conflicts remain semantic candidate failures.
func repairParallelStateConflict(root string) error {
	service, err := NewService(root)
	if err != nil {
		return err
	}
	state := service.reportedStatePath()
	conflicts, err := parallelConflictedFiles(root)
	if err != nil || !slices.Equal(conflicts, []string{state}) {
		return fmt.Errorf("conflict is not limited to generated state")
	}
	if err := takeParallelHeadState(root, state); err != nil {
		return err
	}
	if output, err := exec.Command("git", "-C", root, "cherry-pick", "--quit").CombinedOutput(); err != nil {
		return fmt.Errorf("clear replay state: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func takeParallelHeadState(root, state string) error {
	if output, err := exec.Command("git", "--literal-pathspecs", "-C", root, "checkout", "--ours", "--", state).CombinedOutput(); err != nil {
		return fmt.Errorf("restore aggregate state: %w: %s", err, strings.TrimSpace(string(output)))
	}
	if output, err := exec.Command("git", "--literal-pathspecs", "-C", root, "add", "--", state).CombinedOutput(); err != nil {
		return fmt.Errorf("stage aggregate state: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
