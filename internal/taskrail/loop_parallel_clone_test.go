package taskrail

import (
	"errors"
	"os"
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

// A conflict must reach the child as Git wrote it, even if the caller has already
// recorded a resolution and a Git template brings it into every clone (T-584).
func TestParallelReplayIgnoresRecordedResolutions(t *testing.T) {
	clone, repo := parallelCloneFixture(t)
	for _, root := range []string{repo, clone.pristine} {
		runGit(t, root, "config", "rerere.enabled", "true")
		runGit(t, root, "config", "rerere.autoUpdate", "true")
	}
	commit := func(content string) string {
		t.Helper()
		writeFile(t, filepath.Join(repo, "shared.txt"), content)
		runGit(t, repo, "add", "shared.txt")
		runGit(t, repo, "commit", "-m", "change")
		return gitOutput(t, repo, "rev-parse", "HEAD")
	}
	base := commit("base\n")
	candidate := commit("theirs\n")
	runGit(t, repo, "reset", "--hard", base)
	clone.head = commit("ours\n")
	if err := exec.Command("git", "-C", repo, "cherry-pick", candidate).Run(); err == nil {
		t.Fatal("the candidate does not conflict")
	}
	commit("recorded\n")
	const cache = ".git/rr-cache"
	if err := os.CopyFS(filepath.Join(clone.pristine, cache), os.DirFS(filepath.Join(repo, cache))); err != nil {
		t.Fatal(err)
	}
	for _, object := range []string{clone.head, candidate} {
		if err := clone.fetch(repo, object); err != nil {
			t.Fatal(err)
		}
	}
	if err := clone.rebuild(); err != nil {
		t.Fatal(err)
	}

	_, replayErr := clone.replay(candidate)

	conflicts, err := parallelConflictedFiles(clone.root)
	if err != nil {
		t.Fatal(err)
	}
	content := readFileString(t, filepath.Join(clone.root, "shared.txt"))
	if replayErr == nil || strings.Join(conflicts, ",") != "shared.txt" || !strings.Contains(content, "<<<<<<< HEAD") {
		t.Fatalf("replay = %v, conflicts = %q, content = %q; want an unresolved conflict", replayErr, conflicts, content)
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

// Sequential children work in the source repository itself, so their caller's
// environment stays as it is (T-476).
func TestOnlyParallelLoopsIgnoreRepositoryVariables(t *testing.T) {
	repo, svc := loopFixture(t)
	repository := append(strings.Fields(gitOutput(t, repo, "rev-parse", "--local-env-vars")), "GIT_NAMESPACE", "GIT_REFERENCE_BACKEND")
	other := map[string]string{
		"GIT_AUTHOR_NAME": "Exported", "GIT_CONFIG_PARAMETERS": "'probe.one=1'",
		"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "probe.two", "GIT_CONFIG_VALUE_0": "2",
	}
	for _, name := range repository {
		t.Setenv(name, filepath.Join(repo, "missing"))
	}
	for name, value := range other {
		t.Setenv(name, value)
	}
	if _, err := svc.LoopDryRun(LoopInvocation{DryRun: true, MaxIterations: 2, Parallel: 2}); err != nil {
		t.Fatalf("parallel dry run: %v", err)
	}
	for _, name := range repository {
		if _, kept := other[name]; !kept {
			if value, set := os.LookupEnv(name); set {
				t.Errorf("parallel loop kept %s=%s", name, value)
			}
		}
	}
	for name, value := range other {
		if got := os.Getenv(name); got != value {
			t.Errorf("parallel loop changed %s to %q, want %q", name, got, value)
		}
	}
	t.Setenv("GIT_DIR", svc.paths.GitDir)
	for _, sequential := range []LoopInvocation{{DryRun: true, MaxIterations: 1, Parallel: 2}, {DryRun: true, MaxIterations: 2, Parallel: 1}} {
		if _, err := svc.LoopDryRun(sequential); err != nil {
			t.Fatalf("sequential dry run: %v", err)
		}
		if got := os.Getenv("GIT_DIR"); got != svc.paths.GitDir {
			t.Fatalf("width %d with %d iterations changed GIT_DIR to %q", sequential.Parallel, sequential.MaxIterations, got)
		}
	}
}
