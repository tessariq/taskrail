//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package taskrail

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLoopLaunchChildTerminatesDescendantsAfterLeaderExit(t *testing.T) {
	// The race runtime delays child exit by one second unless this fixture
	// disables that unrelated post-exit sleep.
	raceOptions := os.Getenv("GORACE")
	if raceOptions != "" {
		raceOptions += " "
	}
	t.Setenv("GORACE", raceOptions+"atexit_sleep_ms=0")
	input := loopHelperLaunch(t, "spawn-descendant", nil)
	record := input.Command[len(input.Command)-1]
	result := make(chan struct {
		execution loopChildExecution
		err       error
	}, 1)
	go func() {
		execution, err := launchLoopChild(input)
		result <- struct {
			execution loopChildExecution
			err       error
		}{execution, err}
	}()

	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		if _, err := os.Stat(record + ".descendant"); err == nil {
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("inspect descendant readiness: %v", err)
		}
		select {
		case result := <-result:
			t.Fatalf("launchLoopChild returned before descendant readiness: %+v, %v", result.execution, result.err)
		case <-deadline.C:
			t.Fatal("descendant did not become ready")
		default:
			time.Sleep(time.Millisecond)
		}
	}

	started := time.Now()
	outcome := <-result
	execution, err := outcome.execution, outcome.err
	if err != nil || execution.Failed() {
		t.Fatalf("launchLoopChild = %+v, %v", execution, err)
	}
	if !execution.Containment.TerminationRequested {
		t.Fatalf("containment = %+v, want requested termination", execution.Containment)
	}
	pid, err := strconv.Atoi(string(readBytes(t, record+".descendant")))
	if err != nil {
		t.Fatalf("read descendant pid: %v", err)
	}
	if zombie, err := linuxProcessIsZombie(pid), syscall.Kill(pid, 0); !zombie && err != syscall.ESRCH {
		t.Fatalf("descendant %d remains after containment cleanup: %v", pid, err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("cleanup took %s, want less than one second", elapsed)
	}
}

func TestLoopLaunchChildTerminatesOnContextCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	input := loopHelperLaunch(t, "linger-output", nil)
	input.Context = ctx
	started := time.Now()
	execution, err := launchLoopChild(input)
	if err != nil {
		t.Fatalf("launchLoopChild: %v", err)
	}
	if execution.CancellationError != context.DeadlineExceeded {
		t.Fatalf("cancellation = %v, want deadline exceeded", execution.CancellationError)
	}
	if execution.TimedOut {
		t.Fatalf("execution = %+v, caller cancellation must not report a loop timeout", execution)
	}
	if execution.Signal != syscall.SIGTERM.String() {
		t.Fatalf("signal = %q, want %q", execution.Signal, syscall.SIGTERM.String())
	}
	if !execution.Containment.TerminationRequested || !execution.Failed() {
		t.Fatalf("execution = %+v, want contained cancellation failure", execution)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("cleanup took %s, want less than one second", elapsed)
	}
}

func TestLoopLaunchChildCleansUpAfterContainmentVerificationFailure(t *testing.T) {
	input := loopHelperLaunch(t, "spawn-descendant", nil)
	record := input.Command[len(input.Command)-1]
	original := unixGetpgid
	unixGetpgid = func(int) (int, error) {
		deadline := time.Now().Add(time.Second)
		for {
			if data, err := os.ReadFile(record + ".descendant"); err == nil {
				if _, err := strconv.Atoi(string(data)); err == nil {
					return 0, errors.New("forced containment verification failure")
				}
			}
			if time.Now().After(deadline) {
				return 0, errors.New("forced containment verification failure")
			}
			time.Sleep(time.Millisecond)
		}
	}
	t.Cleanup(func() { unixGetpgid = original })

	started := time.Now()
	execution, err := launchLoopChild(input)
	if err != nil {
		t.Fatalf("launchLoopChild: %v", err)
	}
	if execution.ContainmentError == nil || !execution.Containment.TerminationRequested || !execution.Failed() {
		t.Fatalf("execution = %+v, want containment verification failure after cleanup", execution)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("cleanup took %s, want less than one second", elapsed)
	}
	pid, err := strconv.Atoi(string(readBytes(t, record+".descendant")))
	if err != nil {
		t.Fatalf("read descendant pid: %v", err)
	}
	if zombie, err := linuxProcessIsZombie(pid), syscall.Kill(pid, 0); !zombie && err != syscall.ESRCH {
		t.Fatalf("descendant %d remains after verification cleanup: %v", pid, err)
	}
}

// getpgidAfterExit makes the lookup lose the race with the child's exit and
// answer as macOS does, on every platform.
func getpgidAfterExit(t *testing.T) {
	original := unixGetpgid
	unixGetpgid = func(pid int) (int, error) {
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
			if _, err := original(pid); err == syscall.ESRCH || linuxProcessIsZombie(pid) {
				return -1, syscall.ESRCH
			}
		}
		return 0, errors.New("child did not exit")
	}
	t.Cleanup(func() { unixGetpgid = original })
}

// The exit code of such a child must still count, and its descendants must still end.
func TestLoopLaunchChildContainsLeaderThatExitedBeforeVerification(t *testing.T) {
	getpgidAfterExit(t)
	execution, err := launchLoopChild(loopChildLaunch{
		Command:        []string{"/bin/sh", "-c", "sleep 5 & exit 9"},
		RepositoryRoot: t.TempDir(),
	})
	if err != nil || execution.ContainmentError != nil || execution.ExitCode == nil || *execution.ExitCode != 9 {
		t.Fatalf("launchLoopChild = %+v, %v, want a contained exit 9", execution, err)
	}
	if !execution.Containment.TerminationRequested {
		t.Fatalf("containment = %+v, want the descendant terminated", execution.Containment)
	}
}

// Its descendants still need the watcher if the coordinator is killed (T-430).
func TestUnixContainmentWatchesGroupOfExitedLeader(t *testing.T) {
	getpgidAfterExit(t)
	child := exec.Command("/bin/sh", "-c", "exit 0")
	containment := &unixLoopChildContainment{}
	containment.configure(child)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = child.Wait() }()
	defer containment.stopWatcher()
	if _, err := containment.verify(child.Process.Pid); err != nil || containment.watcher == nil {
		t.Fatalf("verify = %v, watcher %v, want a watched group", err, containment.watcher)
	}
}

// macOS refuses to signal a group whose only member has exited but is not yet
// reaped. That must not count as a process that may still be running (T-461).
func TestLoopLaunchChildContainsExitedLeaderThatRefusesSignals(t *testing.T) {
	replaceUnixKill(t, func(int, syscall.Signal) error { return syscall.EPERM }, "")
	execution, err := launchLoopChild(loopChildLaunch{
		// The unread prompt makes cleanup start before the exit is observed.
		Command:        []string{"/bin/sh", "-c", "exit 1"},
		Prompt:         bytes.Repeat([]byte("x"), 1<<20),
		RepositoryRoot: t.TempDir(),
	})
	if err != nil || execution.ContainmentError != nil || execution.ExitCode == nil || *execution.ExitCode != 1 {
		t.Fatalf("launchLoopChild = %+v, %v, want a contained exit 1", execution, err)
	}
}

func TestLoopLaunchChildReturnsAfterSurvivorEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "child")
	replaceUnixKill(t, func(int, syscall.Signal) error { return nil }, path)
	shortenLoopChildGrace(t, 0)
	originalAlive := unixProcessGroupIsAlive
	unixProcessGroupIsAlive = func(int) (bool, error) { return true, nil }
	t.Cleanup(func() { unixProcessGroupIsAlive = originalAlive })

	input := loopChildLaunch{
		Command:        []string{"/bin/sh", "-c", leaveSurvivorOnce, path},
		RepositoryRoot: t.TempDir(),
	}
	started := time.Now()
	execution, err := launchLoopChild(input)
	if err != nil {
		t.Fatalf("launchLoopChild: %v", err)
	}
	if !execution.Containment.Survivors || execution.ContainmentError == nil || execution.StdoutError == nil {
		t.Fatalf("execution = %+v, want survivor evidence and closed stream failure", execution)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("launchLoopChild returned after %s, want survivor evidence without waiting for the held stream", elapsed)
	}
}

// T-431: a setsid descendant outlives group cleanup and holds every pipe, so
// only abandoning the pipes after the grace can end the wait.
func TestLoopLaunchChildBoundsEscapedPipeHolder(t *testing.T) {
	enableEscapeHelper(t)
	const limit, grace = time.Second, 400 * time.Millisecond
	for _, interrupt := range []bool{false, true} {
		t.Run(map[bool]string{false: "timeout", true: "interrupt"}[interrupt], func(t *testing.T) {
			shortenLoopChildGrace(t, grace)
			var stdout bytes.Buffer
			input := loopChildLaunch{
				// The unread prompt overfills stdin, which the descendant holds too.
				Command:        []string{"/bin/sh", "-c", escapeWithPipes, filepath.Join(t.TempDir(), "record")},
				Prompt:         bytes.Repeat([]byte("x"), 1<<20),
				RepositoryRoot: t.TempDir(),
				Stdout:         &stdout,
			}
			if interrupt {
				ctx, cancel := context.WithCancel(context.Background())
				defer time.AfterFunc(limit, cancel).Stop()
				input.Context = ctx
			} else {
				timeout := limit
				input.Timeout = &timeout
			}

			cpuBefore, started := processCPUTime(t), time.Now()
			execution, err := launchLoopChild(input)
			elapsed, cpu := time.Since(started), processCPUTime(t)-cpuBefore
			if err != nil {
				t.Fatalf("launchLoopChild: %v", err)
			}
			if bound := limit + grace; elapsed < bound || elapsed > bound+2*time.Second {
				t.Fatalf("launchLoopChild returned after %s, want limit plus grace (%s)", elapsed, bound)
			}
			if cpu > limit/2 {
				t.Fatalf("waiting used %s of CPU over %s, want an idle wait", cpu, elapsed)
			}
			violations := loopProcessViolations(execution)
			if timedOut := len(violations) == 1 && violations[0].Code == "timeout"; timedOut == interrupt || len(violations) > 1 || !execution.Failed() {
				t.Fatalf("execution = %+v with violations %+v", execution, violations)
			}
			if execution.ExitCode == nil || *execution.ExitCode != 0 {
				t.Fatalf("exit code = %v, want the leader's own 0", execution.ExitCode)
			}
			if stdout.String() != "late\n" {
				t.Fatalf("stdout = %q, want output written before the limit", stdout.String())
			}
		})
	}
}

func shortenLoopChildGrace(t *testing.T, grace time.Duration) {
	t.Helper()
	original := loopChildTerminationGrace
	loopChildTerminationGrace = grace
	t.Cleanup(func() { loopChildTerminationGrace = original })
}

func processCPUTime(t *testing.T) time.Duration {
	t.Helper()
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		t.Fatal(err)
	}
	return time.Duration(usage.Utime.Nano() + usage.Stime.Nano())
}

func TestLoopLaunchChildForcesProcessGroupTermination(t *testing.T) {
	shortenLoopChildGrace(t, 20*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	input := loopHelperLaunch(t, "ignore-termination", nil)
	input.Context = ctx
	record := input.Command[len(input.Command)-1]
	result := make(chan struct {
		execution loopChildExecution
		err       error
	}, 1)
	go func() {
		execution, err := launchLoopChild(input)
		result <- struct {
			execution loopChildExecution
			err       error
		}{execution, err}
	}()

	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		if _, err := os.Stat(record + ".ready"); err == nil {
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("inspect helper readiness: %v", err)
		}
		select {
		case outcome := <-result:
			t.Fatalf("launchLoopChild returned before helper readiness: %+v, %v", outcome.execution, outcome.err)
		case <-deadline.C:
			t.Fatal("termination-resistant helper did not become ready")
		default:
			time.Sleep(time.Millisecond)
		}
	}

	started := time.Now()
	cancel()
	terminationDeadline := time.NewTimer(loopChildTerminationGrace + 2*time.Second)
	defer terminationDeadline.Stop()
	var outcome struct {
		execution loopChildExecution
		err       error
	}
	select {
	case outcome = <-result:
	case <-terminationDeadline.C:
		t.Fatal("forced process-group termination did not return")
	}
	execution, err := outcome.execution, outcome.err
	if err != nil {
		t.Fatalf("launchLoopChild: %v", err)
	}
	if !execution.Containment.TerminationRequested || !execution.Containment.ForcedTermination || !execution.Failed() {
		t.Fatalf("execution = %+v, want forced containment failure", execution)
	}
	// T-431: forcing used up the grace, but no escaped process held the pipes.
	if execution.PipesAbandoned || execution.StdoutError != nil {
		t.Fatalf("execution = %+v, want streams drained after forced termination", execution)
	}
	if elapsed := time.Since(started); elapsed < loopChildTerminationGrace || elapsed > loopChildTerminationGrace+2*time.Second {
		t.Fatalf("cleanup took %s, want one graceful termination interval", elapsed)
	}
}

// T-430: SIGKILL gives the coordinator no chance to clean up, yet the child and
// its descendant in the same process group must still end.
func TestLoopLaunchChildGroupDiesWithKilledCoordinator(t *testing.T) {
	t.Setenv("GO_WANT_LOOP_CHILD", "1")
	record := filepath.Join(t.TempDir(), "record")
	coordinator := exec.Command(os.Args[0], "-test.run=^TestLoopLaunchChildHelper$", "--", "coordinate", record)
	if err := coordinator.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coordinator.Process.Kill(); _ = coordinator.Wait() })
	group := 0
	for deadline := time.Now().Add(5 * time.Second); group == 0; time.Sleep(time.Millisecond) {
		if data, err := os.ReadFile(record + ".child"); err == nil {
			if group, err = strconv.Atoi(strings.TrimSpace(string(data))); err != nil {
				t.Fatal(err)
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("coordinator's child did not become ready")
		}
	}
	t.Cleanup(func() { _ = syscall.Kill(-group, syscall.SIGKILL) })
	time.Sleep(50 * time.Millisecond)
	if err := syscall.Kill(-group, 0); err != nil {
		t.Fatalf("child group %d ended under a live coordinator: %v", group, err)
	}

	if err := coordinator.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = coordinator.Wait()
	for deadline := time.Now().Add(5 * time.Second); syscall.Kill(-group, 0) != syscall.ESRCH; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("child group %d outlived its killed coordinator", group)
		}
	}
}
