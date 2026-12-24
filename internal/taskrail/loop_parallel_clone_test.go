package taskrail

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func parallelCloneFixture(t *testing.T) (*parallelIntegrationClone, string) {
	t.Helper()
	repo, svc := loopFixture(t)
	snapshot, err := svc.LoopPreflight(LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
	if err != nil {
		t.Fatal(err)
	}
	plan := ParallelPlan{BaseRef: snapshot.Git().Ref, BaseHead: snapshot.Git().Head}
	clone, err := newParallelIntegrationClone(repo, filepath.Join(t.TempDir(), "integration"), plan)
	if err != nil {
		t.Fatal(err)
	}
	return clone, repo
}

// The integration clone can hold the only copy of accepted commits, so a failed
// rebuild must leave it in place for retention (T-428, T-462).
func TestParallelRebuildFailureKeepsPreviousClone(t *testing.T) {
	clone, _ := parallelCloneFixture(t)
	if err := clone.rebuild(); err != nil {
		t.Fatal(err)
	}
	runGit(t, clone.root, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "--allow-empty", "-m", "accepted")
	accepted := gitOutput(t, clone.root, "rev-parse", "HEAD")
	clone.head = strings.Repeat("1", len(accepted))
	if err := clone.rebuild(); !errors.Is(err, errParallelRebuild) {
		t.Fatalf("rebuild at a missing commit = %v, want errParallelRebuild", err)
	}
	if head, err := gitCommand(clone.root, "rev-parse", "HEAD"); err != nil || strings.TrimSpace(head) != accepted {
		t.Fatalf("retained clone head = %q, %v; want %s", head, err, accepted)
	}
}

// With this common setting a fetch starts a daemon whose socket cannot be copied.
func TestParallelFetchStartsNoFilesystemMonitor(t *testing.T) {
	clone, repo := parallelCloneFixture(t)
	runGit(t, repo, "commit", "--allow-empty", "-m", "candidate")
	config := filepath.Join(t.TempDir(), "gitconfig")
	writeFile(t, config, "[core]\n\tfsmonitor = true\n")
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	if err := clone.fetch(repo, gitOutput(t, repo, "rev-parse", "HEAD")); err != nil {
		t.Fatal(err)
	}
	if fileExists(filepath.Join(clone.pristine, ".git", "fsmonitor--daemon.ipc")) {
		_ = exec.Command("git", "-C", clone.pristine, "fsmonitor--daemon", "stop").Run()
		t.Fatal("fetch started a filesystem monitor")
	}
}

// Git commit -C drops leading blank lines and, without an explicit cleanup mode,
// would rewrite the rest. Neither may reject an unchanged candidate.
func TestParallelCommitKeepsUnusualMessages(t *testing.T) {
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "commit.cleanup")
	t.Setenv("GIT_CONFIG_VALUE_0", "strip")
	for name, message := range map[string]string{
		"leading blank lines": "\n  \nsubject\n\nbody\n",
		"inner blank lines":   "subject\n\nbody\n\n\n# kept\n",
	} {
		t.Run(name, func(t *testing.T) {
			root, _ := loopFixture(t)
			head := gitOutput(t, root, "rev-parse", "HEAD")
			writeFile(t, filepath.Join(root, "product.txt"), "product\n")
			runGit(t, root, "add", ".")
			runGit(t, root, "commit", "--cleanup=verbatim", "-m", message)
			candidate := gitOutput(t, root, "rev-parse", "HEAD")
			runGit(t, root, "reset", "--soft", head)
			commit, err := commitParallelCandidate(root, head, candidate)
			if err != nil {
				t.Fatal(err)
			}
			if got := gitOutput(t, root, "show", "-s", "--format=%B", commit); got != strings.TrimSpace(message) {
				t.Fatalf("message = %q, want %q", got, strings.TrimSpace(message))
			}
		})
	}
}

// Git would otherwise look for submodule repositories that a fresh clone lacks.
func TestParallelRebuildIgnoresSubmoduleRecursion(t *testing.T) {
	clone, repo := parallelCloneFixture(t)
	writeFile(t, filepath.Join(repo, ".gitmodules"), "[submodule \"vendor\"]\n\tpath = vendor\n\turl = ./vendor\n")
	runGit(t, repo, "add", ".gitmodules")
	runGit(t, repo, "update-index", "--add", "--cacheinfo", "160000,"+gitOutput(t, repo, "rev-parse", "HEAD")+",vendor")
	runGit(t, repo, "commit", "-m", "add submodule")
	head := gitOutput(t, repo, "rev-parse", "HEAD")
	if err := clone.fetch(repo, head); err != nil {
		t.Fatal(err)
	}
	clone.head = head
	config := filepath.Join(t.TempDir(), "gitconfig")
	writeFile(t, config, "[submodule]\n\trecurse = true\n\tactive = .\n")
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	if err := clone.rebuild(); err != nil {
		t.Fatal(err)
	}
	if err := clone.rebuildWithStagedTree(); err != nil {
		t.Fatal(err)
	}
	if err := restoreParallelClone(clone.root, head, false); err != nil {
		t.Fatalf("roll back: %v", err)
	}
}
