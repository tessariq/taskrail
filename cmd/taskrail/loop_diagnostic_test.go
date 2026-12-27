package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/tessariq/taskrail/internal/taskrail"
)

// TestMain lets the test binary stand in for every process of a loop run: the
// check when it gets no arguments, the child, and the staged Taskrail binary.
func TestMain(m *testing.M) {
	switch {
	case os.Getenv("LOOP_TEST_REJECT") == "":
		// Discovery reports physical paths, but macOS reaches the temporary directory
		// through a symlink and Windows CI through a short name (T-557).
		if dir, err := filepath.EvalSymlinks(os.TempDir()); err == nil {
			for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
				_ = os.Setenv(name, dir)
			}
		}
		os.Exit(m.Run())
	case len(os.Args) == 1:
		recordLoopTestStart("check")
		tamperLoopExecutable("check")
		if _, err := os.Stat(os.Getenv("LOOP_TEST_REJECT")); err == nil {
			os.Exit(9)
		}
	case os.Args[1] == "loop-child":
		if err := runLoopTestChild(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(95)
		}
	default:
		main()
	}
}

// runLoopTestChild completes the selected task with one product file named after
// it, and passes every integration prompt.
func runLoopTestChild() error {
	first, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	if !strings.HasPrefix(first, "Implement the selected task ") {
		recordLoopTestStart("integration child")
		tamperLoopExecutable("aggregate")
		return nil
	}
	id := strings.TrimSuffix(strings.Fields(first)[4], ".")
	recordLoopTestStart(id)
	defer tamperLoopExecutable(id)
	if err := os.WriteFile(id+".txt", []byte(id), 0o644); err != nil {
		return err
	}
	if os.Getenv("LOOP_TEST_STRAY") == "true" {
		if err := exec.Command("git", "checkout", "-b", "side").Run(); err != nil {
			return err
		}
		// Any retained transaction entry fences the repository, but only after
		// the child's own lifecycle commands.
		defer func() { _ = os.MkdirAll(filepath.Join(".git", "taskrail", "transactions", "left"), 0o755) }()
	}
	if occupied := os.Getenv("LOOP_TEST_OCCUPY"); occupied != "" {
		if err := os.WriteFile(occupied, nil, 0o644); err != nil {
			return err
		}
	}
	if err := runLoopTestCommands([][]string{
		{os.Getenv("TASKRAIL"), "start", id},
		{os.Getenv("TASKRAIL"), "complete", id, "--note", "n"},
		{os.Getenv("TASKRAIL"), "verify", id, "--result", "pass", "--summary", "s", "--details", "d"},
	}); err != nil {
		return err
	}
	if id == os.Getenv("LOOP_TEST_INVALID") {
		path := filepath.Join("planning", "tasks", id+".md")
		task, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, bytes.Replace(task, []byte("status: completed"), []byte("status: finished"), 1), 0o644); err != nil {
			return err
		}
	}
	return runLoopTestCommands([][]string{{"git", "add", "."}, {"git", "commit", "-m", "complete " + id}})
}

func runLoopTestCommands(commands [][]string) error {
	for _, args := range commands {
		if output, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			return fmt.Errorf("%v: %w: %s", args, err, output)
		}
	}
	return nil
}

// T-473: the terminal must say why a loop stopped, what it left behind, and what
// to do next, whether a result file was requested, published, or lost.
func TestLoopTerminalOutputExplainsRun(t *testing.T) {
	const first, second, dependent = "T-001-ready", "T-002-ready", "T-003-dependent"
	const noFile, published, occupied = 0, 1, 2
	for _, test := range []struct {
		name       string
		parallel   bool
		reject     string // the check fails while this file exists
		invalid    string // the child leaves this task's file invalid
		stray      bool   // the child switches branch and leaves a pending recovery
		resultFile int
		code       string
		want       []string
		absent     []string
	}{
		{name: "sequential pass", reject: "none", resultFile: published,
			want:   []string{"validation: valid", " in the last iteration, 1 local commit, clean", "remote: not_checked", "violations: none", "remaining work: " + second},
			absent: []string{"warning:", "retained"}},
		{name: "sequential failed check", reject: first + ".txt", code: "check_failed",
			want:   []string{"task " + first + ": check_failed", "  child: exit 0", "completed_pass, status todo -> completed", ", exit 9", "next: Inspect " + first},
			absent: []string{"violations: none"}},
		{name: "sequential occupied result file", reject: first + ".txt", resultFile: occupied, code: "result_file_publish_failed",
			want: []string{"outcome:check_failed", ", exit 9", "next: Inspect " + first}},
		{name: "sequential branch and recovery", reject: "none", stray: true, code: taskrail.MachineCodeRecoveryPending,
			want: []string{"outcome:invalid_postflight", "git: HEAD moved from ", "(started on refs/heads/", "delivery_ref_changed", "mutation violation: recovery_pending: repository recovery is pending; run `taskrail lock status` for the next step; the loop itself ended with invalid_postflight: Inspect " + first, "next: Inspect recovery state"}},
		{name: "parallel pass", parallel: true, reject: "none", resultFile: published,
			want:   []string{"task " + first + ": published as ", "task " + second + ": published as ", "violations: none", "remaining work: " + dependent},
			absent: []string{"warning:", "retained", "not published"}},
		{name: "parallel rejected candidate", parallel: true, reject: second + ".txt", resultFile: published, code: "batch_partial",
			want: []string{"task " + first + ": published as ", "task " + second + ": not published", "selected: " + second, "  completion: none -> ", ", exit 9",
				"integration_failed: integration check failed on ", "retained workspace with candidate ", "remaining work: no eligible task beyond this batch\n", "next: Inspect retained"},
			absent: []string{"violations: none"}},
		{name: "parallel invalid worker", parallel: true, reject: "none", invalid: second, code: "batch_partial",
			want: []string{"\nvalidation: valid", "task " + second + ": not published, worker outcome invalid_postflight",
				"  worker validation: invalid\n    repository_invalid: task " + second + " has invalid status \"finished\"", "retained workspace: ", "remaining work: no eligible task beyond this batch\n"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			setupLoopRun(t, first, second)
			t.Setenv("LOOP_TEST_REJECT", test.reject)
			t.Setenv("LOOP_TEST_INVALID", test.invalid)
			t.Setenv("LOOP_TEST_STRAY", fmt.Sprint(test.stray))
			helper, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			args := []string{"loop", "--check", helper}
			if test.parallel {
				useLoopWorkspaces(t)
				args = append(args, "--parallel", "2", "--max-iterations", "2")
				allowLoopTask(t, dependent, second)
			}
			resultFile := filepath.Join(t.TempDir(), "result.json")
			if test.resultFile != noFile {
				args = append(args, "--result-file", resultFile)
			}
			if test.resultFile == occupied {
				t.Setenv("LOOP_TEST_OCCUPY", resultFile)
			}

			stdout, _, err := runRootSplit(t, slices.Concat(args, []string{"--", helper, "loop-child"})...)

			if code := loopErrorCode(err); code != test.code {
				t.Fatalf("error = %v, want code %q\n%s", err, test.code, stdout)
			}
			if count := strings.Count(stdout, "outcome:"); count != 1 {
				t.Errorf("stdout has %d reports, want 1", count)
			}
			for _, want := range test.want {
				if !strings.Contains(stdout, want) {
					t.Errorf("stdout lacks %q", want)
				}
			}
			for _, absent := range test.absent {
				if strings.Contains(stdout, absent) {
					t.Errorf("stdout contains %q", absent)
				}
			}
			if test.resultFile == published {
				requireLoopReportFields(t, stdout, resultFile)
			}
			if t.Failed() {
				t.Logf("stdout:\n%s", stdout)
			}
		})
	}
}

// requireLoopReportFields looks for the values of the published diagnostic in
// the terminal output, so a field the renderer drops cannot go unnoticed.
func requireLoopReportFields(t *testing.T, stdout, resultFile string) {
	t.Helper()
	document, err := os.ReadFile(resultFile)
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Result *taskrail.LoopDiagnostic
		Error  *struct{ Details *taskrail.LoopDiagnostic }
	}
	if err := json.Unmarshal(document, &envelope); err != nil {
		t.Fatal(err)
	}
	report := envelope.Result
	if report == nil {
		report = envelope.Error.Details
	}
	want := []string{"outcome:" + report.Outcome, fmt.Sprintf(" iterations:%d\n", report.IterationsCompleted), report.Git.Ref, report.Git.HeadBefore, report.Git.HeadAfter,
		report.Storage.Mode + " at " + report.Storage.Root, "from " + report.Review.Source, "next: " + report.NextAction}
	if last := report.LastIteration; last != nil {
		want = append(want, *last.CompletionIDAfter, *last.VerificationIDAfter, last.Policy.Reason, last.Prompt.TemplateSHA256, last.Prompt.RenderedSHA256)
	}
	if report.RemainingTask != nil {
		want = append(want, "remaining work: "+report.RemainingTask.TaskID)
	}
	if batch := report.Parallel; batch != nil {
		for _, worker := range batch.Workers {
			if worker.Workspace != nil {
				want = append(want, ": "+*worker.Workspace)
			}
		}
	}
	for _, value := range want {
		if value == "" || !strings.Contains(stdout, value) {
			t.Errorf("stdout lacks reported value %q", value)
		}
	}
}

func setupLoopRun(t *testing.T, ids ...string) {
	t.Helper()
	clearLoopExecutionEnvironment(t)
	for _, name := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(name, "Loop Child")
	}
	for _, name := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(name, "child@example.test")
	}
	// A line-ending conversion from the machine's configuration would change the
	// files that workers clone.
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "missing"))
	root := setupLoopDryRunRepo(t)
	for _, id := range ids {
		writeTask(t, root, id, "todo", "")
	}
	if output, err := runRoot(t, "repair", "--apply"); err != nil {
		t.Fatalf("repair: %v (%s)", err, output)
	}
	for _, id := range ids {
		if output, err := runRoot(t, "task", "loop", "allow", id, "--reason", "independent work"); err != nil {
			t.Fatalf("allow %s: %v (%s)", id, err, output)
		}
	}
	runLoopGit(t, root, "add", ".")
	runLoopGit(t, root, "commit", "-m", "allow loop tasks")
}

// allowLoopTask commits one more allowed task that waits for dependency.
func allowLoopTask(t *testing.T, id, dependency string) {
	t.Helper()
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	writeTask(t, root, id, "todo", dependency)
	for _, args := range [][]string{{"repair", "--apply"}, {"task", "loop", "allow", id, "--reason", "dependent work"}} {
		if output, err := runRoot(t, args...); err != nil {
			t.Fatalf("%v: %v (%s)", args, err, output)
		}
	}
	runLoopGit(t, root, "add", ".")
	runLoopGit(t, root, "commit", "-m", "allow dependent task")
}

// useLoopWorkspaces gives parallel workspaces a private parent. Windows refuses an
// explicit --workspace-root, and its Git limits path length, which rules out
// t.TempDir.
func useLoopWorkspaces(t *testing.T) {
	t.Helper()
	workspaces, err := os.MkdirTemp("", "lt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(workspaces) })
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, workspaces)
	}
}

func loopErrorCode(err error) string {
	if err == nil {
		return ""
	}
	return taskrail.MachineFailureFor(err).Code
}

// These states need an escaped process, a hostile child, an interrupted
// publication, or a failed cleanup, so the reports are built by hand.
func TestRenderLoopDiagnosticStaysWithinTheEvidence(t *testing.T) {
	const hostile, escaped = "\x1b]0;t\a\u009b2J\u202e\xff\nnext: x", `\x1b]0;t\a\u009b2J\u202e\xff\nnext: x`
	path, commit, gone, partial, gutted := hostile, "c0ffee", filepath.Join(t.TempDir(), "gone"), t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(partial, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	violation := func(code string) []taskrail.MachineViolation {
		return []taskrail.MachineViolation{{Code: code, Message: hostile, Path: &path}}
	}
	report := taskrail.LoopDiagnostic{
		Outcome: "batch_failed", NextAction: hostile, MutationViolations: violation("publish_interrupted"), ProcessViolations: violation("survivors"),
		RemainingTask: &taskrail.TaskLoopRow{TaskID: "T-004-ready", Reason: hostile},
		Git:           taskrail.LoopGitDiagnostic{Ref: "refs/heads/side", HeadBefore: "a", HeadAfter: "b"},
		Parallel: &taskrail.ParallelBatch{
			Plan: taskrail.ParallelPlan{BaseRef: "refs/heads/main"},
			Workers: []taskrail.ParallelWorker{
				{Task: taskrail.TaskLoopRow{TaskID: "T-001-ready"}, Outcome: "completed_pass", Integrated: true, IntegratedCommit: &commit},
				{Task: taskrail.TaskLoopRow{TaskID: "T-002-ready"}, Outcome: "child_failed", Workspace: &gone, Child: taskrail.LoopIterationChild{MayRemain: true}},
				{Task: taskrail.TaskLoopRow{TaskID: "T-003-ready"}, Outcome: "integration_failed", Workspace: &partial, Violations: violation("cleanup_failed"),
					Check: &taskrail.ParallelCheck{Evidence: taskrail.LoopCheckEvidence{Path: hostile}}},
				{Task: taskrail.TaskLoopRow{TaskID: "T-005-ready"}, Outcome: "child_failed", Workspace: &gutted},
				{Task: taskrail.TaskLoopRow{TaskID: "T-006-ready"}, Outcome: "child_failed"},
			},
			Integration: taskrail.ParallelIntegration{Workspace: &partial},
		},
	}

	text := renderLoopDiagnostic(report)

	for _, want := range []string{
		"git: HEAD moved from a to b (started on refs/heads/main, now on refs/heads/side)", "task T-001-ready: publication not confirmed", "  integrated as c0ffee in the integration workspace",
		"task T-002-ready: not published", "  child: no exit status", "  workspace missing: ",
		"task T-003-ready: not published", "  workspace may be incomplete after a failed cleanup: " + partial,
		"\nretained integration workspace: " + partial, "  workspace has no Git repository: " + gutted, "  workspace removed",
		"process violation: survivors: " + escaped, "batch violation: publish_interrupted: " + escaped + " (" + escaped + ")",
		"warning: a process started by this loop may still be running", "remaining work: T-004-ready", "\nnext: " + escaped,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("report lacks %q", want)
		}
	}
	if strings.ContainsAny(text, "\x1b\a\u009b\u202e") || strings.Count(text, "\nnext: ") != 1 {
		t.Error("report lets a value control the terminal or add a line")
	}

	unread := renderLoopDiagnostic(taskrail.LoopDiagnostic{LastIteration: &taskrail.LoopIteration{TaskID: "T-001-ready"}})
	for _, want := range []string{"lifecycle: not observed", "git: could not be read afterwards"} {
		if !strings.Contains(unread, want) {
			t.Errorf("report of unread evidence lacks %q", want)
		}
	}
	unconfirmed := renderLoopDiagnostic(taskrail.LoopDiagnostic{
		Git:                taskrail.LoopGitDiagnostic{Ref: "refs/heads/main", HeadBefore: "a", HeadAfter: "b", Descendant: true, Commits: []string{"b"}},
		MutationViolations: violation("postflight_evidence_missing"),
		Parallel:           &taskrail.ParallelBatch{Integration: taskrail.ParallelIntegration{Workspace: &partial, CleanupFailed: true}},
	})
	for _, want := range []string{"1 local commit, not clean or not confirmed clean", "integration workspace may be incomplete after a failed cleanup", "remaining work: not determined"} {
		if !strings.Contains(unconfirmed, want) {
			t.Errorf("report of an unconfirmed tree lacks %q", want)
		}
	}
	// A pending recovery also ends as invalid_postflight, but reads nothing again.
	for _, reread := range []bool{false, true} {
		checked := renderLoopDiagnostic(taskrail.LoopDiagnostic{Outcome: "invalid_postflight", GitReread: reread,
			Git:           taskrail.LoopGitDiagnostic{HeadBefore: "a", HeadAfter: "b", Descendant: true},
			LastIteration: &taskrail.LoopIteration{Check: &taskrail.LoopCheckEvidence{}}})
		if strings.Contains(checked, "(observed before the check)") == reread {
			t.Errorf("report with Git read again %t says it was observed before the check: %t", reread, reread)
		}
	}
	if t.Failed() {
		t.Logf("reports:\n%q\n%q", text, unread)
	}
}

// Only the report of an unreadable task file needs the path: every other message
// names its subject.
func TestLoopValidationTextNamesAnUnreadableTask(t *testing.T) {
	root := setupRepo(t)
	writeTask(t, root, "T-001-odd", "odd", "")
	tasks := filepath.Join(root, "planning", "tasks")
	if err := os.WriteFile(filepath.Join(tasks, "T-002-broken.md"), []byte("broken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Windows changes a name that is not UTF-8, and some file systems refuse it.
	notUTF8 := runtime.GOOS != "windows" && os.WriteFile(filepath.Join(tasks, "T-003-\xff.md"), []byte("broken\n"), 0o644) == nil
	service, err := taskrail.NewService(root)
	if err != nil {
		t.Fatal(err)
	}
	list, err := service.TaskLoopList()
	if err != nil {
		t.Fatal(err)
	}
	report := &loopReport{}
	report.validation("", taskrail.ValidationResult{Violations: list.Violations})
	want := []string{
		"validation: invalid",
		"    repository_invalid: parse task: missing frontmatter start (planning/tasks/T-002-broken.md)",
		"    repository_invalid: planning/tasks/T-003-\\xff.md: parse task: missing frontmatter start",
		`    repository_invalid: task T-001-odd has invalid status "odd"`,
	}
	if !notUTF8 {
		want = slices.Delete(want, 2, 3)
	}
	if !slices.Equal(report.lines, want) {
		t.Fatalf("lines = %q, want %q", report.lines, want)
	}
}
