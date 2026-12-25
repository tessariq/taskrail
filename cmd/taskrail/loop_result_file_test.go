package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tessariq/taskrail/internal/taskrail"
)

// T-463: the destination check must not depend on Taskrail loading the
// repository, and a destination it accepts must still receive the refusal.
func TestLoopResultFileStaysOutsideRepositoryWhenDiscoveryFails(t *testing.T) {
	main := setupLoopDryRunRepo(t)
	base := t.TempDir()
	worktree, outside := filepath.Join(base, "repo"), filepath.Join(base, "repo-results")
	malformed, bare, plain := filepath.Join(base, "malformed"), filepath.Join(base, "bare.git"), filepath.Join(base, "plain")
	nested, managed, gitAbove := filepath.Join(worktree, "nested"), filepath.Join(base, "managed"), filepath.Join(base, "git-above")
	runLoopGit(t, main, "worktree", "add", "--quiet", "-b", "linked", worktree)
	runLoopGit(t, base, "init", "--quiet", "--bare", bare)
	runLoopGit(t, base, "init", "--quiet", nested)
	runLoopGit(t, base, "init", "--quiet", gitAbove)
	links := filepath.Join(gitAbove, "links")
	for _, dir := range []string{outside, malformed, plain, links} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeLoopFixture(t, filepath.Join(malformed, ".git"), "no pointer\n")
	for _, marker := range []string{
		filepath.Join(worktree, ".taskrail"), filepath.Join(gitAbove, "sub", ".taskrail"),
		filepath.Join(managed, ".taskrail"), filepath.Join(managed, "alias", ".Taskrail"),
	} {
		if err := os.MkdirAll(marker, 0o755); err != nil {
			t.Fatal(err)
		}
		writeLoopFixture(t, filepath.Join(marker, "config.yml"), "layout_version: 99\n")
	}

	damaged := filepath.Join(managed, "damaged")
	if err := os.MkdirAll(filepath.Join(damaged, ".taskrail", "config.yml"), 0o755); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name, start, dir, code string
	}{
		{"worktree from a subdirectory", filepath.Join(worktree, "planning"), worktree, taskrail.MachineCodePathBlocked},
		{"Git directory", worktree, filepath.Join(main, ".git", "worktrees", "repo"), taskrail.MachineCodePathBlocked},
		{"Git common directory", worktree, filepath.Join(main, ".git"), taskrail.MachineCodePathBlocked},
		{"outside", worktree, outside, taskrail.MachineCodeIncompatibleLayout},
		{"outside a repository whose Git directory is unknown", malformed, outside, taskrail.MachineCodePathBlocked},
		{"Git common directory of the managed repository around a nested one", nested, filepath.Join(main, ".git"), taskrail.MachineCodePathBlocked},
		{"outside a nested repository", nested, outside, taskrail.MachineCodeRepositoryInvalid},
		{"managed root without Git above a marker alias", filepath.Join(managed, "alias"), managed, taskrail.MachineCodePathBlocked},
		{"managed root without Git above a damaged marker", damaged, managed, taskrail.MachineCodePathBlocked},
		{"outside a managed root without Git", managed, outside, taskrail.MachineCodeIncompatibleLayout},
		{"Git worktree above a managed root", filepath.Join(gitAbove, "sub"), gitAbove, taskrail.MachineCodePathBlocked},
		{"bare repository", bare, filepath.Join(bare, "refs"), taskrail.MachineCodePathBlocked},
		{"no repository", plain, outside, taskrail.MachineCodeNotInitialized},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertLoopResultRefusal(t, test.start, test.dir, test.code)
		})
	}

	t.Run("symlinks through one repository into another", func(t *testing.T) {
		first, second := filepath.Join(plain, "first"), filepath.Join(links, "second")
		for link, target := range map[string]string{first: links, second: worktree} {
			if err := os.Symlink(target, link); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
		}
		start := filepath.Join(first, "second")
		assertLoopResultRefusal(t, start, worktree, taskrail.MachineCodePathBlocked)
		assertLoopResultRefusal(t, start, gitAbove, taskrail.MachineCodePathBlocked)
		assertLoopResultRefusal(t, start, outside, taskrail.MachineCodeRepositoryInvalid)
	})
}

// T-472, T-479: an unset shell variable must not pass for an omitted flag.
func TestLoopRefusesEmptyFlagValuesBeforeAnyChild(t *testing.T) {
	clearLoopExecutionEnvironment(t)
	root := setupLoopDryRunRepo(t)
	writeTask(t, root, "T-001-ready", "todo", "")
	for _, args := range [][]string{
		{"repair", "--apply"},
		{"task", "loop", "allow", "T-001-ready", "--reason", "test execution"},
	} {
		if output, err := runRoot(t, args...); err != nil {
			t.Fatalf("%v: %v (%s)", args, err, output)
		}
	}
	runLoopGit(t, root, "add", ".")
	runLoopGit(t, root, "commit", "-m", "allow loop task")
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	child := []string{"--", git, "commit", "--allow-empty", "-m", "child ran"}
	head := loopGitOutput(t, root, "rev-parse", "HEAD")

	assertRefused := func(t *testing.T, flags, child []string) {
		t.Helper()
		stdout, _, err := runRootSplit(t, slices.Concat([]string{"loop"}, flags, child)...)
		if err == nil || taskrail.MachineFailureFor(err).Code != taskrail.MachineCodeInvalidArguments {
			t.Fatalf("loop error = %v, want invalid_arguments (stdout %q)", err, stdout)
		}
		if slices.Contains(flags, "--json") {
			if failure := decodeMachineError(t, stdout); failure.Code != taskrail.MachineCodeInvalidArguments {
				t.Fatalf("envelope = %s, want invalid_arguments", stdout)
			}
		}
		if after := loopGitOutput(t, root, "rev-parse", "HEAD"); after != head {
			t.Fatal("refused loop started a child")
		}
	}
	modes := []struct {
		name  string
		flags []string
		child []string
	}{
		{"sequential", nil, child},
		{"parallel", []string{"--parallel", "2", "--max-iterations", "2", "--check", git}, child},
		{"dry run", []string{"--dry-run", "--json"}, nil},
		{"parallel dry run without a check", []string{"--dry-run", "--json", "--parallel", "2", "--max-iterations", "2"}, nil},
	}
	assertAllModesRefuse := func(t *testing.T, flag string) {
		t.Helper()
		for _, test := range modes {
			for _, empty := range [][]string{{flag, ""}, {flag + "="}} {
				t.Run(test.name+" "+empty[0], func(t *testing.T) {
					assertRefused(t, slices.Concat(test.flags, empty), test.child)
				})
			}
		}
	}
	const authorization = "--allow-prompt-override-sha256"
	assertAllModesRefuse(t, "--result-file")
	assertAllModesRefuse(t, authorization)
	t.Run("published refusal", func(t *testing.T) {
		result := filepath.Join(t.TempDir(), "result.json")
		assertRefused(t, []string{"--result-file", result, authorization, ""}, child)
		document, err := os.ReadFile(result)
		if err != nil {
			t.Fatal(err)
		}
		envelope, err := taskrail.DecodeMachineEnvelope(document)
		if err != nil || envelope.Error == nil || envelope.Error.Code != taskrail.MachineCodeInvalidArguments {
			t.Fatalf("envelope = %s (decode error %v), want invalid_arguments", document, err)
		}
	})

	_, _, err = runRootSplit(t, slices.Concat([]string{"loop"}, child)...)
	if loopGitOutput(t, root, "log", "-1", "--format=%s") != "child ran\n" {
		t.Fatalf("loop without the flags did not run its child: %v", err)
	}

	prompts := filepath.Join(root, ".taskrail", "prompts", "v1")
	if err := os.MkdirAll(prompts, 0o755); err != nil {
		t.Fatal(err)
	}
	writeLoopFixture(t, filepath.Join(prompts, "task-implementation.md"), "Replacement prompt.\n")
	runLoopGit(t, root, "add", ".")
	runLoopGit(t, root, "commit", "-m", "replace prompt")
	// assertRefused compares against head, so move it past the prompt commit.
	head = loopGitOutput(t, root, "rev-parse", "HEAD")
	t.Run("replacement prompt", func(t *testing.T) { assertAllModesRefuse(t, authorization) })
}

// assertLoopResultRefusal runs the loop from start and requires code, with an
// envelope carrying it in dir unless dir itself is what was refused.
func assertLoopResultRefusal(t *testing.T, start, dir, code string) {
	t.Helper()
	t.Chdir(start)
	result := filepath.Join(dir, "result.json")
	t.Cleanup(func() { _ = os.Remove(result) })

	_, _, err := runRootSplit(t, "loop", "--result-file", result, "--", "not-run")
	if err == nil || taskrail.MachineFailureFor(err).Code != code {
		t.Fatalf("loop error = %v, want code %s", err, code)
	}
	document, readErr := os.ReadFile(result)
	if code == taskrail.MachineCodePathBlocked {
		if !os.IsNotExist(readErr) {
			t.Fatalf("refused destination was written: %s (%v)", document, readErr)
		}
		return
	}
	if readErr != nil {
		t.Fatalf("accepted destination has no envelope: %v", readErr)
	}
	envelope, err := taskrail.DecodeMachineEnvelope(document)
	if err != nil || envelope.Error == nil || envelope.Error.Code != code {
		t.Fatalf("envelope = %s (decode error %v), want code %s", document, err, code)
	}
	if err := os.Remove(result); err != nil {
		t.Fatal(err)
	}
}

func writeLoopFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
