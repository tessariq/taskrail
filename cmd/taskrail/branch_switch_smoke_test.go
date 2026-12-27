package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/tessariq/taskrail/internal/taskrail"
)

var printedSteps = regexp.MustCompile("run `(test [^`]+|git [^`]+)`")

// Git replaces the ignored marker of a local plan without a warning when a branch
// brings a committed plan (T-536). The journey runs the steps exactly as printed, more
// than once, because users switch back and forth.
func TestPrintedStepsKeepBothPlansAcrossBranchSwitches(t *testing.T) {
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("the printed steps need a POSIX shell")
	}
	root := filepath.Join(t.TempDir(), "it's an app")
	run := func(args ...string) {
		t.Helper()
		if out, err := runRoot(t, args...); err != nil {
			t.Fatalf("%v: %v (%s)", args, err, out)
		}
	}
	var printed []string
	refuse := func(steps string) {
		t.Helper()
		before := treeDigests(t, root)
		if err := exec.Command(shell, "-c", steps).Run(); err == nil {
			t.Errorf("repeated steps did not stop: %s", steps)
		}
		assertSameTree(t, before, treeDigests(t, root))
	}
	// follow runs the steps of a refusal. Afterwards neither they nor any earlier ones, for
	// example from the shell history, may change anything.
	follow := func(code string, args ...string) {
		t.Helper()
		_, _, textErr := runRootSplit(t, args...)
		stdout, _, _ := runRootSplit(t, append(args, "--json")...)
		failure := decodeMachineError(t, stdout)
		if textErr == nil || failure.Message != textErr.Error() || failure.Code != code {
			t.Fatalf("%v: text %v, JSON %s %q; want %s", args, textErr, failure.Code, failure.Message, code)
		}
		steps := printedSteps.FindStringSubmatch(failure.Message)
		if steps == nil {
			t.Fatalf("%v names no steps: %s", args, failure.Message)
		}
		if out, err := exec.Command(shell, "-c", steps[1]).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v (%s)", steps[1], err, out)
		}
		if !slices.Contains(printed, steps[1]) {
			printed = append(printed, steps[1])
		}
		for _, steps := range printed {
			refuse(steps)
		}
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFileCLI(t, name, body)
	}
	requireFile := func(name, want string) {
		t.Helper()
		if got := readFileCLI(t, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}

	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	driftGit(t, "init", "--quiet", "--initial-branch=main")
	requireRecoveryDirectoryDurability(t, root)
	write("src/a", "a")
	driftGit(t, "add", "-A")
	driftGit(t, "commit", "--quiet", "-m", "base")
	driftGit(t, "branch", "old")
	run("init")
	run("task", "new", "--title", "Committed", "--spec-ref", "specs/v0.1.0.md#summary")
	driftGit(t, "add", "-A")
	driftGit(t, "commit", "--quiet", "-m", "plan")
	driftGit(t, "checkout", "--quiet", "old")
	run("task", "new", "--title", "Local", "--spec-ref", "specs/v0.1.0.md#summary")
	write(".taskrail/local/prompts/v1/note.md", "local prompt")
	write(".taskrail/local/planning/artifacts/a.txt", "local artifact")

	requirePlan := func(task string) {
		t.Helper()
		run("validate")
		run("task", "show", task)
	}
	driftGit(t, "checkout", "--quiet", "main")
	t.Chdir("src")
	follow(taskrail.MachineCodeRepositoryInvalid, "status")
	t.Chdir(root)
	requirePlan("T-001-committed")
	write("planning/artifacts/verify/b.txt", "committed artifact")

	for range 2 {
		driftGit(t, "checkout", "--quiet", "old")
		for _, args := range [][]string{{"next"}, {"init", "--local"}, {"status"}} {
			if _, err := runRoot(t, args...); err == nil || !strings.Contains(err.Error(), "taskrail-local-plan") {
				t.Fatalf("%v beside a plan that was set aside = %v", args, err)
			}
		}
		follow(taskrail.MachineCodeNotInitialized, "start", "T-001-local")
		requirePlan("T-001-local")

		// Without the steps on main, only the marker is missing afterwards.
		driftGit(t, "checkout", "--quiet", "main")
		driftGit(t, "checkout", "--quiet", "old")
		follow(taskrail.MachineCodeRepositoryInvalid, "init", "--local")
		requirePlan("T-001-local")
		requireFile(".taskrail/local/prompts/v1/note.md", "local prompt")
		requireFile(".taskrail/local/planning/artifacts/a.txt", "local artifact")

		driftGit(t, "checkout", "--quiet", "main")
		write(".git/taskrail-local-plan/other", "taken since the steps were printed")
		refuse(printed[0])
		if err := os.RemoveAll(filepath.Join(".git", "taskrail-local-plan")); err != nil {
			t.Fatal(err)
		}
		follow(taskrail.MachineCodeRepositoryInvalid, "next")
		requirePlan("T-001-committed")
		requireFile("planning/artifacts/verify/b.txt", "committed artifact")
		if status := driftGit(t, "status", "--porcelain"); status != "" {
			t.Errorf("git status = %q", status)
		}
	}
}
