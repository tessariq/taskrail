package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/tessariq/taskrail/internal/taskrail"
)

// recordLoopTestStart notes that a loop started this process. The one named by
// LOOP_TEST_LINGER then runs until the loop ends it.
func recordLoopTestStart(name string) {
	record := os.Getenv("LOOP_TEST_STARTS")
	if record == "" {
		return
	}
	file, err := os.OpenFile(record, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		os.Exit(96)
	}
	_, _ = file.WriteString(name + "\n")
	_ = file.Close()
	if name == os.Getenv("LOOP_TEST_LINGER") {
		time.Sleep(time.Minute)
	}
}

// interruptWhen is a context canceled by the first look at it after reached
// becomes true. That pins an interrupt to a state of the loop, not to a time.
type interruptWhen struct {
	context.Context
	cancel  context.CancelCauseFunc
	reached func() bool
}

func (c interruptWhen) Err() error {
	if c.Context.Err() == nil && c.reached() {
		c.cancel(errors.New("test interrupt"))
	}
	return c.Context.Err()
}

// setLoopContext makes the loop itself look at ctx. The context that the loop
// derives for SIGHUP would not ask ctx again (T-570).
func setLoopContext(t *testing.T, root *cobra.Command, ctx context.Context) {
	t.Helper()
	loop, _, err := root.Find([]string{"loop"})
	if err != nil {
		t.Fatal(err)
	}
	prepare := loop.PersistentPreRun
	loop.PersistentPreRun = func(cmd *cobra.Command, args []string) {
		prepare(cmd, args)
		cmd.SetContext(ctx)
	}
}

// T-474: an interrupted loop starts nothing more, says that it was interrupted,
// and blames neither a finished task nor the check.
func TestLoopReportsInterrupts(t *testing.T) {
	const first, second = "T-001-ready", "T-002-ready"
	started := func(line string) func(string) bool {
		return func(string) bool {
			record, _ := os.ReadFile(os.Getenv("LOOP_TEST_STARTS"))
			return strings.Contains("\n"+string(record), "\n"+line+"\n")
		}
	}
	for _, test := range []struct {
		name     string
		parallel bool
		linger   string // the process that runs until it is interrupted
		reached  func(root string) bool
		starts   string
		when     string
		verify   func(taskrail.LoopDiagnostic) bool
	}{
		{name: "before the first child", starts: "", when: "before the child for " + first + " started",
			// The grant for a child is the last thing the loop writes before it starts one.
			reached: func(root string) bool {
				lock, _ := os.ReadFile(filepath.Join(root, ".git", "taskrail", "mutation.lock"))
				return bytes.Contains(lock, []byte(`"delegation_digest":"`))
			},
			verify: func(r taskrail.LoopDiagnostic) bool {
				return r.LastIteration == nil && r.RemainingTask.TaskID == first && r.Git.HeadBefore == r.Git.HeadAfter
			}},
		{name: "while a child runs", linger: first, reached: started(first), starts: first, when: "while the child for " + first + " ran",
			verify: func(r taskrail.LoopDiagnostic) bool {
				return r.LastIteration.Outcome == "child_failed" && !r.LastIteration.Child.TimedOut
			}},
		{name: "between child and check", starts: first, when: "before the check of " + first + " started",
			reached: func(root string) bool {
				subject, _ := exec.Command("git", "-C", root, "log", "-1", "--format=%s").Output()
				return string(bytes.TrimSpace(subject)) == "complete "+first
			},
			verify: func(r taskrail.LoopDiagnostic) bool {
				return r.LastIteration.Outcome == "completed_pass" && r.LastIteration.Check == nil && r.Git.HeadBefore != r.Git.HeadAfter
			}},
		{name: "while the check runs", linger: "check", reached: started("check"), starts: first + " check", when: "while the check of " + first + " ran",
			verify: func(r taskrail.LoopDiagnostic) bool {
				check := r.LastIteration.Check
				return r.LastIteration.Outcome == "completed_pass" && len(check.ProcessViolations) == 1 && check.ProcessViolations[0].Code == "interrupted"
			}},
		{name: "between two tasks", reached: started("check"), starts: first + " check", when: "after " + first + " was delivered",
			verify: func(r taskrail.LoopDiagnostic) bool {
				return r.LastIteration.Outcome == "completed_pass" && r.LastIteration.Check.ProcessViolations != nil && r.IterationsCompleted == 1
			}},
		{name: "while a worker runs", parallel: true, linger: second, starts: first + " " + second, when: "before its workers finished",
			// The first worker is done once it has released the lock of its clone.
			reached: func(string) bool {
				locks, _ := filepath.Glob(filepath.Join(os.TempDir(), "taskrail-parallel-*", "worker-01", ".git", "taskrail", "mutation.lock"))
				return started(first)("") && started(second)("") && len(locks) == 0
			},
			verify: func(r taskrail.LoopDiagnostic) bool {
				workers := r.Parallel.Workers
				return workers[0].Outcome == "completed_pass" && len(workers[0].Violations) == 0 && workers[0].Workspace != nil &&
					workers[1].Outcome == "child_failed" && len(workers[1].Violations) == 1 && workers[1].Violations[0].Code == "interrupted" &&
					len(r.Parallel.Integration.Children) == 0 && len(r.Parallel.Delivery.PendingTasks) == 2 && r.IterationsCompleted == 2
			}},
	} {
		t.Run(test.name, func(t *testing.T) {
			setupLoopRun(t, first, second)
			root, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			helper, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("LOOP_TEST_REJECT", "none")
			t.Setenv("LOOP_TEST_STARTS", filepath.Join(t.TempDir(), "starts"))
			t.Setenv("LOOP_TEST_LINGER", test.linger)
			resultFile := filepath.Join(t.TempDir(), "result.json")
			args := []string{"loop", "--max-iterations", "2", "--check", helper, "--result-file", resultFile}
			if test.parallel {
				useLoopWorkspaces(t)
				args = append(args, "--parallel", "2")
			}
			inner, cancel := context.WithCancelCause(context.Background())
			defer cancel(nil)
			ctx := interruptWhen{inner, cancel, func() bool { return test.reached(root) }}
			if test.linger != "" {
				// The loop only waits while a child runs, so something else has to look.
				go func() {
					for ctx.Err() == nil {
						time.Sleep(10 * time.Millisecond)
					}
				}()
			}
			var stdout bytes.Buffer
			command := newRootCmd(append(args, "--", helper, "loop-child"))
			setLoopContext(t, command, ctx)
			command.SetOut(&stdout)

			err = command.Execute()

			if code := loopErrorCode(err); code != "child_failed" {
				t.Fatalf("error = %v, want child_failed\n%s", err, &stdout)
			}
			document, err := os.ReadFile(resultFile)
			if err != nil {
				t.Fatal(err)
			}
			var envelope struct {
				Error struct{ Details taskrail.LoopDiagnostic }
			}
			if err := json.Unmarshal(document, &envelope); err != nil {
				t.Fatal(err)
			}
			report := envelope.Error.Details
			reason := "the loop was interrupted " + test.when + ": test interrupt"
			if process := report.ProcessViolations; len(process) != 1 || process[0].Code != "interrupted" || process[0].Message != reason || len(report.MutationViolations) != 0 {
				t.Errorf("violations = %+v and %+v, want only %q", process, report.MutationViolations, reason)
			}
			if !strings.Contains(stdout.String(), "interrupted: "+reason+"\n") {
				t.Errorf("terminal report does not name the interrupt")
			}
			record, _ := os.ReadFile(os.Getenv("LOOP_TEST_STARTS"))
			if starts := strings.Fields(string(record)); strings.Join(starts, " ") != test.starts && (!test.parallel || len(starts) != 2) {
				t.Errorf("started %q, want %q", starts, test.starts)
			}
			if test.parallel && !strings.Contains(stdout.String(), "no failure of its own") {
				t.Errorf("terminal report does not clear the finished worker")
			}
			if !test.verify(report) {
				t.Errorf("unexpected report")
			}
			if t.Failed() {
				t.Logf("stdout:\n%s\nresult:\n%s", &stdout, document)
			}
		})
	}
}
