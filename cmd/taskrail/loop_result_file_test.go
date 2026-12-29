package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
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
		filepath.Join(nested, ".Taskrail"), // discovery fails here before it could reach an outer plan (T-542)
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

	t.Run("argument refusal in a repository that cannot be loaded", func(t *testing.T) {
		assertLoopResultRefusal(t, worktree, worktree, taskrail.MachineCodePathBlocked, "--check", "", "--", "not-run")
		assertLoopResultRefusal(t, worktree, outside, taskrail.MachineCodeInvalidArguments, "--check", "", "--", "not-run")
		stdout, _, _ := runRootSplit(t, "loop", "--json", "--check", "", "--result-file", filepath.Join(worktree, "result.json"))
		if failure := decodeMachineError(t, stdout); failure.Code != taskrail.MachineCodeInvalidArguments {
			t.Fatalf("stdout = %s, want the envelope of the refused argument", stdout)
		}
	})

	t.Run("symlinks through one repository into another", func(t *testing.T) {
		first, second := filepath.Join(plain, "first"), filepath.Join(links, "second")
		for link, target := range map[string]string{first: links, second: worktree} {
			if err := os.Symlink(target, link); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
		}
		start := filepath.Join(first, "second")
		assertLoopResultRefusal(t, start, worktree, taskrail.MachineCodePathBlocked)
		assertLoopResultRefusal(t, start, gitAbove, taskrail.MachineCodeIncompatibleLayout) // it only holds the link
		assertLoopResultRefusal(t, start, outside, taskrail.MachineCodeIncompatibleLayout)

		inner := filepath.Join(plain, "planning")
		if err := os.Symlink(filepath.Join(worktree, "planning"), inner); err != nil {
			t.Fatal(err)
		}
		assertLoopResultRefusal(t, inner, worktree, taskrail.MachineCodePathBlocked)
	})
}

// T-557: below a linked directory the shell takes ".." from the physical one,
// while Go takes it from PWD.
func TestRelativeResultFileFromALinkedRepository(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows drops .. before it follows a link, in the shell too")
	}
	repo := setupUninitializedGitRepo(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(repo, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for destination, want := range map[string]string{
		"../result.json": "--timeout must be a positive Go duration",
		"result.json":    "must be outside repository inputs",
	} {
		// The variable makes TestMain run the real main.
		command := exec.Command(os.Args[0], "loop", "--result-file", destination, "--timeout", "0s", "--", "not-run")
		command.Dir, command.Env = link, append(os.Environ(), "LOOP_TEST_REJECT=unused", "PWD="+link)
		if output, err := command.CombinedOutput(); err == nil || !strings.Contains(string(output), want) {
			t.Errorf("%s: %v\n%s", destination, err, output)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(repo), "result.json")); err != nil {
		t.Errorf("the result file is not beside the physical repository: %v", err)
	}
}

// T-472, T-479: an unset shell variable must not pass for an omitted flag.
// T-490: neither mode may drop the envelope of a combination it refuses.
func TestLoopRefusesArgumentsBeforeAnyChild(t *testing.T) {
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
	t.Run("child of a dry run", func(t *testing.T) { assertRefused(t, []string{"--dry-run", "--json"}, child) })
	t.Run("JSON execution", func(t *testing.T) { assertRefused(t, []string{"--json"}, child) })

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

// T-483: an argument refusal reaches a valid destination and comes before the
// implicit bootstrap. An unusable destination is still the error reported.
func TestLoopArgumentRefusalsReachTheResultFileOnly(t *testing.T) {
	repo := setupUninitializedGitRepo(t)
	outside := t.TempDir()
	invalid := taskrail.MachineCodeInvalidArguments
	child := []string{"--", "not-run"}
	review := []string{"--parallel", "2", "--max-iterations", "2", "--check", "git", "--delivery", "review", "--review-adapter", "git"}
	for _, test := range []struct {
		name, code string
		args       []string
	}{
		{"empty check", invalid, slices.Concat([]string{"--check", ""}, child)},
		{"zero timeout", invalid, slices.Concat([]string{"--timeout", "0s"}, child)},
		{"missing child", invalid, []string{"--max-iterations", "1"}},
		{"repeated flag", invalid, slices.Concat([]string{"--check", "git", "--check", "git"}, child)},
		{"empty authorization", invalid, slices.Concat([]string{"--allow-prompt-override-sha256", ""}, child)},
		{"unresolvable check", invalid, slices.Concat([]string{"--check", filepath.Join(outside, "missing")}, child)},
		{"JSON requested", invalid, slices.Concat([]string{"--json"}, child)},
		{"more iterations than parallel", invalid, slices.Concat([]string{"--parallel", "2", "--max-iterations", "3", "--check", "git"}, child)},
		{"review without a timeout", invalid, slices.Concat(review, child)},
		{"review without a protocol", taskrail.MachineCodeUnsupported, slices.Concat(review, []string{"--timeout", "1m"}, child)},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertLoopResultRefusal(t, repo, outside, test.code, test.args...)
			assertNoLocalBootstrap(t, repo)
		})
	}

	t.Run("no result file", func(t *testing.T) {
		_, _, err := runRootSplit(t, "loop", "--allow-prompt-override-sha256", "", "--", "not-run")
		if err == nil || taskrail.MachineFailureFor(err).Code != invalid {
			t.Fatalf("loop error = %v, want %s", err, invalid)
		}
		assertNoLocalBootstrap(t, repo)
	})

	t.Run("dry run", func(t *testing.T) {
		result := filepath.Join(outside, "dry-run.json")
		_, _, err := runRootSplit(t, "loop", "--dry-run", "--result-file", result)
		if err == nil || taskrail.MachineFailureFor(err).Code != invalid {
			t.Fatalf("loop error = %v, want %s", err, invalid)
		}
		if _, err := os.Stat(result); !os.IsNotExist(err) {
			t.Fatalf("dry run wrote a result file: %v", err)
		}
	})

	t.Run("failed publication", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		if probe, err := os.Create(filepath.Join(dir, "probe")); err == nil {
			_ = probe.Close()
			t.Skip("directory permissions do not stop writes here")
		}
		stdout, _, err := runRootSplit(t, "loop", "--json", "--result-file", filepath.Join(dir, "result.json"), "--check", "", "--", "not-run")
		if err == nil || taskrail.MachineFailureFor(err).Code != "result_file_publish_failed" || !strings.Contains(err.Error(), "--check requires") {
			t.Fatalf("loop error = %v, want result_file_publish_failed naming the refusal", err)
		}
		if failure := decodeMachineError(t, stdout); failure.Code != invalid {
			t.Fatalf("stdout = %s, want the envelope of the refused argument", stdout)
		}
	})

	t.Run("destination inside the repository", func(t *testing.T) {
		assertLoopResultRefusal(t, repo, repo, taskrail.MachineCodePathBlocked, "--check", "", "--", "not-run")
	})

	t.Run("JSON output, then an existing destination", func(t *testing.T) {
		result := filepath.Join(outside, "json.json")
		args := []string{"loop", "--json", "--result-file", result, "--", "not-run"}
		stdout, _, _ := runRootSplit(t, args...)
		published, err := os.ReadFile(result)
		if err != nil || decodeMachineError(t, stdout).Code != invalid || decodeMachineError(t, string(published)).Code != invalid {
			t.Fatalf("stdout %s, result file %s (%v), want %s in both", stdout, published, err, invalid)
		}
		stdout, _, err = runRootSplit(t, args...)
		if err == nil || taskrail.MachineFailureFor(err).Code != taskrail.MachineCodeDestinationExists {
			t.Fatalf("loop error = %v, want %s", err, taskrail.MachineCodeDestinationExists)
		}
		if failure := decodeMachineError(t, stdout); failure.Code != invalid {
			t.Fatalf("stdout = %s, want the envelope of the refused argument", stdout)
		}
		if content, err := os.ReadFile(result); err != nil || string(content) != string(published) {
			t.Fatalf("existing destination = %q (%v), want it untouched", content, err)
		}
	})
}

// T-485: pflag stops at the flag it rejects, so the destination and the dry run
// must be read from the whole argument list.
func TestLoopFlagsThatCannotBeParsedReachTheResultFile(t *testing.T) {
	repo := setupUninitializedGitRepo(t)
	outside := t.TempDir()
	result, other := filepath.Join(outside, "result.json"), filepath.Join(outside, "other.json")
	inside := filepath.Join(repo, "result.json")
	existing := filepath.Join(outside, "existing.json")
	writeLoopFixture(t, existing, "keep")
	relative, err := filepath.Rel(repo, result)
	if err != nil {
		t.Skipf("no relative path to the destination: %v", err)
	}
	invalid := taskrail.MachineCodeInvalidArguments
	for _, test := range []struct {
		name string
		// invalid means published. An empty code means nothing is published, and the
		// code of the terminal error is not checked.
		code string
		args []string
	}{
		{"malformed value before", invalid, []string{"--timeout", "abc", "--result-file", result, "--", "not-run"}},
		{"malformed value after", invalid, []string{"--result-file", result, "--timeout", "abc", "--", "not-run"}},
		{"unknown flag, relative path", invalid, []string{"--nope", "--result-file=" + relative, "--", "not-run"}},
		{"last destination wins", invalid, []string{"--result-file", other, "--nope", "operand", "--result-file", result}},
		{"dry run switched off", invalid, []string{"--dry-run", "--nope", "--result-file", result, "--dry-run=false"}},
		{"dry run of the child", invalid, []string{"--nope", "--result-file", result, "--", "not-run", "--dry-run"}},
		{"destination before a separator taken as a value", invalid, []string{"--result-file", result, "--timeout", "--", "not-run"}},
		{"dry run as a value", invalid, []string{"--nope", "--check", "--dry-run", "--result-file", result}},

		{"dry run before", "", []string{"--dry-run", "--nope", "--result-file", result}},
		{"dry run after", "", []string{"--nope", "--result-file", result, "--dry-run=true"}},
		{"malformed dry run", "", []string{"--dry-run=maybe", "--dry-run=false", "--result-file", result}},
		{"destination after a separator taken as a value", "", []string{"--result-file", other, "--timeout", "--", "not-run", "--result-file", result}},
		{"dry run after a separator taken as a value", "", []string{"--result-file", result, "--check", "--", "--nope", "--dry-run"}},
		{"last destination missing", "", []string{"--result-file", result, "--nope", "--result-file"}},
		{"destination inside the repository", taskrail.MachineCodePathBlocked, []string{"--nope", "--result-file", inside}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Cleanup(func() { _ = os.Remove(result) })
			_, _, err := runRootSplit(t, slices.Concat([]string{"loop"}, test.args)...)
			if err == nil || (test.code != "" && taskrail.MachineFailureFor(err).Code != test.code) {
				t.Fatalf("loop error = %v, want code %s", err, test.code)
			}
			if !strings.Contains(err.Error(), "unknown flag: --nope") && !strings.Contains(err.Error(), "invalid argument") {
				t.Errorf("loop error = %v, want it to name the rejected flag", err)
			}
			document, readErr := os.ReadFile(result)
			if test.code == invalid {
				if readErr != nil || decodeMachineError(t, string(document)).Message != err.Error() {
					t.Fatalf("result file = %s (%v), want the envelope of %v", document, readErr, err)
				}
			} else if !os.IsNotExist(readErr) {
				t.Fatalf("result file = %s (%v), want none", document, readErr)
			}
			for _, path := range []string{other, inside} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("%s was written: %v", path, err)
				}
			}
			assertNoLocalBootstrap(t, repo)
		})
	}

	t.Run("empty destination keeps its own error", func(t *testing.T) {
		_, _, err := runRootSplit(t, "loop", "--nope", "--result-file", "")
		if err == nil || !strings.Contains(err.Error(), "non-empty path") || !strings.Contains(err.Error(), "--nope") {
			t.Fatalf("loop error = %v, want the empty destination and the rejected flag", err)
		}
	})

	t.Run("JSON output keeps its envelope", func(t *testing.T) {
		for path, code := range map[string]string{result: invalid, existing: taskrail.MachineCodeDestinationExists} {
			stdout, _, err := runRootSplit(t, "loop", "--nope", "--result-file", path, "--json")
			if failure := decodeMachineError(t, stdout); failure.Code != invalid || failure.Message != "unknown flag: --nope" {
				t.Errorf("stdout = %s, want the envelope of the rejected flag", stdout)
			}
			if err == nil || taskrail.MachineFailureFor(err).Code != code {
				t.Errorf("loop error = %v, want code %s", err, code)
			}
		}
		if content, err := os.ReadFile(existing); err != nil || string(content) != "keep" {
			t.Errorf("existing destination = %q (%v), want it untouched", content, err)
		}
	})

	t.Run("unwritable stdout does not hide the errors", func(t *testing.T) {
		closed, err := os.Create(filepath.Join(outside, "stdout"))
		if err != nil {
			t.Fatal(err)
		}
		if err := closed.Close(); err != nil {
			t.Fatal(err)
		}
		cmd := newRootCmd([]string{"loop", "--nope", "--result-file", existing, "--json"})
		cmd.SetOut(closed)
		err = cmd.Execute()
		if err == nil || taskrail.MachineFailureFor(err).Code != taskrail.MachineCodeDestinationExists || !strings.Contains(err.Error(), "--nope") {
			t.Fatalf("loop error = %v, want the existing destination and the rejected flag", err)
		}
	})
}

// assertLoopResultRefusal runs the loop from start and requires code, with an
// envelope carrying it in dir unless dir itself is what was refused. Without
// args the invocation is valid.
func assertLoopResultRefusal(t *testing.T, start, dir, code string, args ...string) {
	t.Helper()
	t.Chdir(start)
	result := filepath.Join(dir, "result.json")
	t.Cleanup(func() { _ = os.Remove(result) })

	if len(args) == 0 {
		args = []string{"--", "not-run"}
	}
	_, _, err := runRootSplit(t, slices.Concat([]string{"loop", "--result-file", result}, args)...)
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
