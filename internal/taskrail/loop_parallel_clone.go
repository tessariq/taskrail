package taskrail

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

var errParallelRebuild = errors.New("integration clone could not be rebuilt")

// parallelIntegrationClone separates what children and checks can change from
// what later candidates start from. They run only in root, whose .git can hide
// state that changes a later replay or commit: hooks, attributes, replace refs,
// FETCH_HEAD. Instead of looking for such state, Taskrail recreates root from
// pristine, a clone without a checkout in which nothing but Git's own object
// transfer runs (T-462).
type parallelIntegrationClone struct {
	root     string
	pristine string
	head     string   // last accepted integration commit
	replaced []string // previous roots, deleted as far as possible
}

// ignoreExportedRepository drops the variables that point Git at a repository.
// Git obeys them over its working directory, so with GIT_DIR exported, as a hook
// or wrapper can, workers committed to the source instead of their clone (T-476).
// Changing this process's environment reaches every Git command and child of the
// loop.
func ignoreExportedRepository() error {
	names, err := gitRepositoryVariables()
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := os.Unsetenv(name); err != nil {
			return fmt.Errorf("ignore %s: %w", name, err)
		}
	}
	return nil
}

// gitRepositoryVariables lists the variables that point Git at a repository.
// Configuration passed in GIT_CONFIG_PARAMETERS and GIT_CONFIG_COUNT is not
// among them, as when Git enters another repository itself. Git's list omits
// GIT_NAMESPACE, which hides the source's branches from a clone, and
// GIT_REFERENCE_BACKEND, which can make every clone use the source's refs.
func gitRepositoryVariables() ([]string, error) {
	output, err := exec.Command("git", "rev-parse", "--local-env-vars").Output()
	if err != nil {
		return nil, fmt.Errorf("list Git repository variables: %w", err)
	}
	names := append(strings.Fields(string(output)), "GIT_NAMESPACE", "GIT_REFERENCE_BACKEND")
	return slices.DeleteFunc(names, func(name string) bool {
		return name == "GIT_CONFIG_PARAMETERS" || name == "GIT_CONFIG_COUNT"
	}), nil
}

func newParallelIntegrationClone(source, root string, plan ParallelPlan) (*parallelIntegrationClone, error) {
	depth := 0
	if plan.Workspace.CloneDepth != nil {
		depth = *plan.Workspace.CloneDepth
	}
	// Shorter than the name of root, for the path limits described at the
	// candidate export (T-427).
	clone := &parallelIntegrationClone{root: root, pristine: filepath.Join(filepath.Dir(root), "base"), head: plan.BaseHead}
	return clone, parallelClone(source, clone.pristine, plan.BaseRef, plan.BaseHead, depth, "--no-checkout")
}

// fetch copies one object and what it needs into pristine. Git names objects by
// content, so state left in the source repository can make this fail but cannot
// substitute other content. Protocol 2 is what serves an object no ref names. A
// filesystem monitor would leave a socket in pristine, which cannot be copied.
func (c *parallelIntegrationClone) fetch(source, object string) error {
	output, err := exec.Command("git", "-C", c.pristine, "-c", "protocol.version=2", "-c", "core.fsmonitor=false", "fetch", "--no-tags",
		"--no-write-fetch-head", "--no-auto-maintenance", parallelFileURL(source), object).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

// rebuild replaces root, including its .git, with a checkout of the last
// accepted commit. The previous root can hold the only retained copy of accepted
// commits, so it returns when this fails. It is moved before it is deleted
// because a child may leave files that cannot be deleted, such as a read-only
// module cache; those must not stop the batch.
func (c *parallelIntegrationClone) rebuild() error {
	// As short as the name of pristine, which is shorter than the name of root.
	old := filepath.Join(filepath.Dir(c.root), fmt.Sprintf("o%d", len(c.replaced)))
	err := os.Rename(c.root, old)
	moved := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: %w", errParallelRebuild, err)
	}
	if err := c.populate(); err != nil {
		if moved {
			if restoreErr := errors.Join(os.RemoveAll(c.root), os.Rename(old, c.root)); restoreErr != nil {
				err = fmt.Errorf("%w; the previous clone is at %s: %w", err, old, restoreErr)
			}
		}
		return fmt.Errorf("%w: %w", errParallelRebuild, err)
	}
	if moved {
		c.replaced = append(c.replaced, old)
		_ = os.RemoveAll(old)
	}
	return nil
}

// populate and rebuildWithStagedTree keep Git out of submodules, whose
// repositories the clone does not have, even if the caller's configuration
// recurses into them.
func (c *parallelIntegrationClone) populate() error {
	if err := os.CopyFS(filepath.Join(c.root, ".git"), os.DirFS(filepath.Join(c.pristine, ".git"))); err != nil {
		return err
	}
	if output, err := exec.Command("git", "-C", c.root, "-c", "submodule.recurse=false", "reset", "--quiet", "--hard", c.head).CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

// replay applies a candidate to the index and worktree of root. A Git template can
// bring recorded resolutions into every clone. If rerere applied one here, the
// candidate could skip its conflict child, or the marker check would miss what Git
// wrote (T-584).
func (c *parallelIntegrationClone) replay(commit string) ([]byte, error) {
	return exec.Command("git", "-C", c.root, "-c", "rerere.enabled=false", "cherry-pick", "--no-commit", commit).CombinedOutput()
}

// scratch lists everything but root, for workspace cleanup to delete.
func (c *parallelIntegrationClone) scratch() []string {
	return append([]string{c.pristine}, c.replaced...)
}

// rebuildWithStagedTree carries a conflict child's resolution into a rebuilt
// root. Nothing else the child left is kept, so its other unstaged output is
// gone from here on.
func (c *parallelIntegrationClone) rebuildWithStagedTree() error {
	output, err := gitCommand(c.root, "write-tree")
	if err != nil {
		return fmt.Errorf("write resolved tree: %w", err)
	}
	tree := strings.TrimSpace(output)
	if err := c.fetch(c.root, tree); err != nil {
		return fmt.Errorf("copy resolved tree: %w", err)
	}
	if err := c.rebuild(); err != nil {
		return err
	}
	if output, err := exec.Command("git", "-C", c.root, "-c", "submodule.recurse=false", "read-tree", "--reset", "-u", tree).CombinedOutput(); err != nil {
		return fmt.Errorf("check out resolved tree: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

// commitParallelCandidate commits the validated index with the metadata of the
// frozen candidate. The caller's own Git configuration still applies and can run
// hooks that change either, so the resulting commit is compared with both.
func commitParallelCandidate(root, head, candidate string) (string, error) {
	tree, err := gitCommand(root, "write-tree")
	if err != nil {
		return "", fmt.Errorf("write validated tree: %w", err)
	}
	want, err := readParallelCommit(root, candidate)
	if err != nil {
		return "", err
	}
	// Background maintenance could still write to root while it is replaced.
	command := exec.Command("git", "-C", root, "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "--cleanup=verbatim", "-C", candidate)
	committer := want.metadata[3:6]
	command.Env = append(os.Environ(), "GIT_COMMITTER_NAME="+committer[0], "GIT_COMMITTER_EMAIL="+committer[1], "GIT_COMMITTER_DATE="+committer[2])
	if output, err := command.CombinedOutput(); err != nil {
		return "", fmt.Errorf("commit integrated candidate: %w: %s", err, strings.TrimSpace(string(output)))
	}
	got, err := readParallelCommit(root, "HEAD")
	if err != nil {
		return "", err
	}
	switch {
	case got.tree != strings.TrimSpace(tree):
		return "", fmt.Errorf("integration commit %s differs from its validated tree", got.id)
	case got.parents != head:
		return "", fmt.Errorf("integration commit %s does not directly follow %s", got.id, head)
	case !slices.Equal(got.metadata, want.metadata):
		return "", fmt.Errorf("metadata of integration commit %s differs from its frozen candidate", got.id)
	}
	return got.id, nil
}

type parallelCommit struct {
	id, tree, parents string
	// metadata holds author name, email, and date, the same for the committer,
	// and the message.
	metadata []string
}

func readParallelCommit(root, revision string) (parallelCommit, error) {
	output, err := gitCommand(root, "show", "-s", "--no-show-signature", "--format=%H%x00%T%x00%P%x00%an%x00%ae%x00%aI%x00%cn%x00%ce%x00%cI%x00%B", revision)
	if err != nil {
		return parallelCommit{}, fmt.Errorf("read commit metadata: %w", err)
	}
	fields := strings.Split(strings.TrimSpace(output), "\x00")
	if len(fields) != 10 || fields[6] == "" || fields[7] == "" || fields[8] == "" {
		return parallelCommit{}, fmt.Errorf("commit %s has invalid metadata", revision)
	}
	// Git commit -C drops leading blank lines, so they are not a difference. The
	// indentation of the first text line is kept.
	message := fields[9]
	leading := len(message) - len(strings.TrimLeftFunc(message, unicode.IsSpace))
	fields[9] = message[strings.LastIndex(message[:leading], "\n")+1:]
	return parallelCommit{id: fields[0], tree: fields[1], parents: fields[2], metadata: fields[3:]}, nil
}
