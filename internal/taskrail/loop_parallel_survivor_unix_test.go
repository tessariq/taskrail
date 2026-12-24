//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package taskrail

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A process that outlives its child may still write to the shared integration
// clone, so no later candidate or aggregate child may build on it (T-431, T-461).
func TestParallelIntegrationStopsAfterUncontainedProcess(t *testing.T) {
	ignored := func(int, syscall.Signal) error { return nil }
	refused := func(int, syscall.Signal) error { return syscall.EPERM }
	for name, tc := range map[string]struct {
		script string
		kill   func(int, syscall.Signal) error
		check  bool
		reason string
	}{
		"candidate check holds pipes":        {escapeWithPipes, syscall.Kill, true, "output pipes were still held"},
		"conflict child holds pipes":         {escapeWithPipes, syscall.Kill, false, "output pipes were still held"},
		"candidate check cannot be signaled": {leaveSurvivorOnce, refused, true, "operation not permitted"},
		"conflict child has survivors":       {leaveSurvivorOnce, ignored, false, "has survivors"},
	} {
		t.Run(name, func(t *testing.T) {
			enableEscapeHelper(t)
			shortenLoopChildGrace(t, 100*time.Millisecond)
			path := filepath.Join(t.TempDir(), "child")
			replaceUnixKill(t, tc.kill, path)
			timeout := time.Second
			invocation := LoopInvocation{MaxIterations: 1, Timeout: &timeout, Child: []string{"/bin/sh", "-c", tc.script, path}}
			failed := 1
			if tc.check {
				failed = 0
				invocation.Check = writeLoopScript(t, path, tc.script)
			}

			batch, violations := integrateConflictThenValid(t, context.Background(), invocation)

			worker := batch.Workers[failed]
			for owner, reported := range map[string][]MachineViolation{"worker": worker.Violations, "batch": violations} {
				if len(reported) != 1 || reported[0].Code != "integration_failed" || !strings.Contains(reported[0].Message, tc.reason) {
					t.Errorf("%s violations = %+v, want integration_failed with %q", owner, reported, tc.reason)
				}
			}
			accepted := []string{"T-001-ready", "T-002-ready", "T-003-ready"}[:failed]
			if worker.Outcome != "integration_failed" || batch.Integration.AggregatePass || len(batch.Integration.Children) != failed ||
				!slices.Equal(batch.Integration.AcceptedTasks, accepted) {
				t.Fatalf("worker outcome = %q, integration = %+v, want nothing after the uncontained process", worker.Outcome, batch.Integration)
			}
			if !(LoopDiagnostic{Parallel: &batch}).ProcessMayRemain() {
				t.Error("diagnostic does not say that a process may remain")
			}
		})
	}
}

// Ending a timed-out child and its descendant leaves nothing that could write,
// so the next candidate is still considered.
func TestParallelIntegrationContinuesAfterContainedTimeout(t *testing.T) {
	timeout := time.Second
	script := `cat >/dev/null; [ -e "$0.done" ] || { : >"$0.done"; sleep 5 & wait; }`
	batch, violations := integrateConflictThenValid(t, context.Background(), LoopInvocation{MaxIterations: 1, Timeout: &timeout,
		Child: []string{"/bin/sh", "-c", script, filepath.Join(t.TempDir(), "child")}})
	if len(violations) != 0 || !batch.Integration.AggregatePass || !batch.Integration.Children[0].Child.TimedOut ||
		!slices.Equal(batch.Integration.AcceptedTasks, []string{"T-001-ready", "T-003-ready"}) {
		t.Fatalf("integration = %+v, violations = %+v, want only the timed-out candidate rejected", batch.Integration, violations)
	}
	if (LoopDiagnostic{Parallel: &batch}).ProcessMayRemain() {
		t.Error("diagnostic claims that a contained process may remain")
	}
}

// Neither the aggregate child nor the final check may attest a head that a
// survivor could still change (T-461).
func TestParallelAggregateRejectsSurvivors(t *testing.T) {
	for _, failed := range []string{"aggregate child", "final check"} {
		t.Run(failed, func(t *testing.T) {
			clearLoopChildEnvironment(t)
			shortenLoopChildGrace(t, 20*time.Millisecond)
			path := filepath.Join(t.TempDir(), "child")
			replaceUnixKill(t, func(int, syscall.Signal) error { return nil }, path)
			script := writeLoopScript(t, path, leaveSurvivorOnce)
			invocation := LoopInvocation{MaxIterations: 1, Child: []string{script}}
			if failed == "final check" {
				invocation.Child, invocation.Check = []string{"/bin/sh", "-c", "cat >/dev/null"}, script
			}
			root, svc := loopFixture(t)
			snapshot, err := svc.LoopPreflight(invocation)
			if err != nil {
				t.Fatal(err)
			}
			batch := ParallelBatch{}
			passed, violations := svc.runParallelAggregateChild(context.Background(), invocation, snapshot, parallelCloneOf(t, root), &batch, nil, nil)
			reasons := violations
			if check := batch.Integration.Check; check != nil {
				reasons = append(reasons, check.Evidence.ProcessViolations...)
			}
			if passed || !strings.Contains(fmt.Sprint(violations), failed) || !strings.Contains(fmt.Sprint(reasons), "has survivors") {
				t.Fatalf("aggregate passed = %t, reasons = %+v, want a %s rejected for its survivor", passed, reasons, failed)
			}
			if !(LoopDiagnostic{Parallel: &batch}).ProcessMayRemain() {
				t.Error("diagnostic does not say that a process may remain")
			}
		})
	}
}

// A review adapter that leaves a process may still be publishing, although its
// receipt says only that the call failed (T-473).
func TestReviewAdapterReportsUncontainedProcess(t *testing.T) {
	enableEscapeHelper(t)
	clearLoopChildEnvironment(t)
	shortenLoopChildGrace(t, 100*time.Millisecond)
	timeout := time.Second
	invocation := LoopInvocation{Timeout: &timeout}
	repo, svc := loopFixture(t)
	for name, call := range map[string]func(*ParallelBatch) error{
		"capabilities": func(batch *ParallelBatch) error {
			return svc.negotiateReviewAdapter(context.Background(), invocation, batch, io.Discard)
		},
		"operation": func(batch *ParallelBatch) error {
			_, err := callCheckedReviewAdapter(context.Background(), invocation, batch, ReviewAdapterRequest{Repository: repo}, io.Discard)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			adapter := writeLoopScript(t, filepath.Join(t.TempDir(), "adapter"), escapeWithPipes)
			batch := ParallelBatch{Plan: ParallelPlan{ReviewAdapter: &adapter}}
			if err := call(&batch); err == nil || !(LoopDiagnostic{Parallel: &batch}).ProcessMayRemain() {
				t.Fatalf("adapter error = %v, want a failure that says a process may remain", err)
			}
		})
	}
}

// replaceUnixKill keeps cleanup from ending the process a script recorded with
// leaveSurvivorOnce, then ends it with the test.
func replaceUnixKill(t *testing.T, kill func(int, syscall.Signal) error, path string) {
	t.Helper()
	original := unixKill
	unixKill = kill
	t.Cleanup(func() {
		unixKill = original
		if data, err := os.ReadFile(path + ".survivor"); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})
}

func writeLoopScript(t *testing.T, path, script string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// integrateConflictThenValid integrates three candidates: the second conflicts
// with the first, and the third is valid on its own.
func integrateConflictThenValid(t *testing.T, ctx context.Context, invocation LoopInvocation) (ParallelBatch, []MachineViolation) {
	t.Helper()
	return integrateParallelFixtures(t, ctx, invocation, []parallelFixture{
		{"T-001-ready", map[string]string{"shared.txt": "T-001-ready\n"}},
		{"T-002-ready", map[string]string{"shared.txt": "T-002-ready\n"}},
		{"T-003-ready", map[string]string{"independent.txt": "T-003-ready\n"}},
	})
}

type parallelFixture struct {
	id    string
	files map[string]string
}

// integrateParallelFixtures integrates one candidate commit per fixture, in order.
func integrateParallelFixtures(t *testing.T, ctx context.Context, invocation LoopInvocation, fixtures []parallelFixture) (ParallelBatch, []MachineViolation) {
	t.Helper()
	clearLoopChildEnvironment(t)
	repo, svc := loopFixture(t)
	for _, fixture := range fixtures {
		writeTask(t, repo, fixture.id, fixture.id, "todo", "high", "specs/v0.1.0.md#summary", nil)
	}
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "prepare batch")
	root := filepath.Join(t.TempDir(), "integration")
	batch := ParallelBatch{Integration: ParallelIntegration{AcceptedTasks: []string{}, Workspace: &root}}
	for _, fixture := range fixtures {
		batch.Workers = append(batch.Workers, parallelCandidateFixture(t, repo, fixture.id, func(root string) {
			for file, content := range fixture.files {
				writeFile(t, filepath.Join(root, file), content)
			}
		}))
	}
	snapshot, err := svc.LoopPreflight(invocation)
	if err != nil {
		t.Fatal(err)
	}
	plan := ParallelPlan{BaseRef: snapshot.Git().Ref, BaseHead: snapshot.Git().Head}
	batch.Integration.BaseHead = plan.BaseHead
	violations := svc.integrateParallelWorkers(ctx, invocation, snapshot, plan, root, &batch, nil, nil)
	return batch, violations
}

// escapeWithPipes exits only once its descendant has left the process group.
const escapeWithPipes = `exec 3<&0
"$LOOP_ESCAPE_HELPER" '-test.run=^TestLoopEscapeHelper$' -- -c ': >"$0.escaped"; sleep 0.05; echo late; exec sleep 5' "$0" <&3 &
while [ ! -e "$0.escaped" ]; do sleep 0.01; done`

// leaveSurvivorOnce lets every later launch pass, so a batch that wrongly goes
// on would accept later candidates and the aggregate child.
const leaveSurvivorOnce = `cat >/dev/null; [ -e "$0.survivor" ] || { sleep 5 & echo $! >"$0.survivor"; }`

func enableEscapeHelper(t *testing.T) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOOP_ESCAPE_HELPER", executable)
}

// TestLoopEscapeHelper stands in for the setsid command, which macOS lacks. The
// tests that need it must run there, so they fail rather than skip (T-461).
func TestLoopEscapeHelper(t *testing.T) {
	separator := slices.Index(os.Args, "--")
	if os.Getenv("LOOP_ESCAPE_HELPER") == "" || separator < 0 {
		return
	}
	if _, err := syscall.Setsid(); err != nil {
		t.Fatalf("leave the process group: %v", err)
	}
	t.Fatal(syscall.Exec("/bin/sh", append([]string{"sh"}, os.Args[separator+1:]...), os.Environ()))
}
