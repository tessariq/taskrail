package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tessariq/taskrail/internal/taskrail"
)

// tamperLoopExecutable changes a staged copy of Taskrail when LOOP_TEST_TAMPER
// names this process and a way to do it: the copy the process was given, or else
// the one in the source repository.
func tamperLoopExecutable(name string) {
	who, how, _ := strings.Cut(os.Getenv("LOOP_TEST_TAMPER"), " ")
	if who == "" || who != name {
		return
	}
	staged := []string{os.Getenv("TASKRAIL")}
	if staged[0] == "" {
		staged, _ = filepath.Glob(filepath.Join(os.Getenv("LOOP_TEST_SOURCE"), ".git", "taskrail", "executables", "*"))
		staged = slices.DeleteFunc(staged, func(path string) bool { return strings.Contains(path, ".owner-") })
	}
	if len(staged) != 1 {
		os.Exit(94)
	}
	change := func() error {
		if how != "edit" {
			if err := os.RemoveAll(staged[0]); err != nil || how == "delete" {
				return err
			}
		}
		return os.WriteFile(staged[0], []byte("changed"), 0o700)
	}
	// A virus scanner on Windows can briefly block changes to a program that just ran.
	err := change()
	for attempt := 0; err != nil && attempt < 20; attempt++ {
		time.Sleep(100 * time.Millisecond)
		err = change()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(94)
	}
}

// T-487: whichever process changed the staged executable, the loop fails, reports
// it once (a worker as worker_cleanup_failed), and gives up its lock. The unchanged
// runs are in TestLoopTerminalOutputExplainsRun.
func TestLoopReportsChangedStagedExecutable(t *testing.T) {
	const first, second = "T-001-ready", "T-002-ready"
	for _, test := range []struct {
		name, tamper    string
		tasks           []string
		args            []string
		code, violation string
		starts          string
	}{
		{"last child", first + " edit", []string{first, second}, nil, "invalid_postflight", "executable_changed", first},
		{"earlier child", first + " replace", []string{first, second}, []string{"--max-iterations", "2"}, "invalid_postflight", "executable_changed", first},
		{"child of the only task", first + " delete", []string{first}, []string{"--max-iterations", "2"}, "invalid_postflight", "executable_changed", first},
		{"check", "check replace", []string{first, second}, []string{"--max-iterations", "2"}, "check_failed", "executable_changed", first + " check"},
		{"aggregate child of a batch", "aggregate delete", []string{first, second}, []string{"--max-iterations", "2", "--parallel", "2"}, "batch_partial", "executable_changed", ""},
		// The worker's copy and lock belong to its clone, not to the source.
		{"worker of a batch", second + " replace", []string{first, second}, []string{"--max-iterations", "2", "--parallel", "2"}, "batch_partial", "worker_cleanup_failed", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			setupLoopRun(t, test.tasks...)
			useLoopWorkspaces(t)
			source, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			helper, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			starts, resultFile := filepath.Join(t.TempDir(), "starts"), filepath.Join(t.TempDir(), "result.json")
			t.Setenv("LOOP_TEST_REJECT", "none")
			t.Setenv("LOOP_TEST_STARTS", starts)
			t.Setenv("LOOP_TEST_SOURCE", source)
			t.Setenv("LOOP_TEST_TAMPER", test.tamper)
			args := slices.Concat([]string{"loop", "--check", helper, "--result-file", resultFile}, test.args, []string{"--", helper, "loop-child"})

			stdout, _, err := runRootSplit(t, args...)

			if code := loopErrorCode(err); code != test.code {
				t.Errorf("error = %v, want %s", err, test.code)
			}
			if count := strings.Count(stdout, test.violation+": "); count != 1 {
				t.Errorf("terminal reports the change %d times, want once", count)
			}
			document, err := os.ReadFile(resultFile)
			if err != nil {
				t.Fatal(err)
			}
			if count := strings.Count(string(document), `"`+test.violation+`"`); count != 1 {
				t.Errorf("result file reports the change %d times, want once", count)
			}
			var envelope struct {
				Error struct{ Details taskrail.LoopDiagnostic }
			}
			if err := json.Unmarshal(document, &envelope); err != nil {
				t.Fatal(err)
			}
			if next := envelope.Error.Details.NextAction; test.violation == "executable_changed" && (!strings.Contains(next, "Do not run the changed staged executable ") || !strings.Contains(next, "The mutation lock was released.")) {
				t.Errorf("next action %q does not say what became of the executable and the lock", next)
			}
			if record, _ := os.ReadFile(starts); test.starts != "" && strings.Join(strings.Fields(string(record)), " ") != test.starts {
				t.Errorf("started %q, want %q", record, test.starts)
			}
			if output, err := runRoot(t, "lock", "status", "--json"); err != nil || !strings.Contains(output, `"held": false`) {
				t.Errorf("lock status = %s (%v), want it released", output, err)
			}
			if t.Failed() {
				t.Logf("stdout:\n%s\nresult:\n%s", stdout, document)
			}
		})
	}
}

// T-487: closing the loop can find a failure although no child ran. A pending
// recovery must not hide it.
func TestRecordLoopRecoveryKeepsCloseFailureWithoutIteration(t *testing.T) {
	report := taskrail.LoopDiagnostic{Outcome: "invalid_postflight", NextAction: "Clear the lock.",
		MutationViolations: []taskrail.MachineViolation{{Code: "lock_release_failed"}}}

	kept := recordLoopRecovery(&report, errors.New("pending"))

	if violations := report.MutationViolations; !kept || len(violations) != 2 || violations[0].Code != "lock_release_failed" || !strings.Contains(violations[1].Message, "Clear the lock.") {
		t.Fatalf("kept %t, report %+v", kept, report)
	}
}
