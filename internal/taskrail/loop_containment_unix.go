//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package taskrail

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const unixContainmentLimitation = "privileged or undetectable session escape is not certified as contained"

var (
	unixGetpgid             = syscall.Getpgid
	unixProcessGroupIsAlive = unixProcessGroupExists
	unixKill                = syscall.Kill
	linuxProcRoot           = "/proc"
)

type unixLoopChildContainment struct {
	processGroup int
	processID    int
	leaderReaped bool
	leaderExit   int
	leaderSignal string
	watcher      *exec.Cmd
}

func newLoopChildContainment() (loopChildContainment, error) {
	return &unixLoopChildContainment{}, nil
}

func (c *unixLoopChildContainment) configure(child *exec.Cmd) {
	child.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func (c *unixLoopChildContainment) verify(pid int) (loopChildContainmentEvidence, error) {
	c.processGroup = pid
	c.processID = pid
	group, err := unixGetpgid(pid)
	// macOS answers ESRCH for a child that has exited but is not yet reaped, which
	// CI for T-470 exposed. Start returned, so the child had joined its own group
	// before it ran. Nothing reaps it before this returns, so its ID still names
	// that group.
	if err == syscall.ESRCH {
		group, err = pid, nil
	}
	if err != nil {
		return c.evidence(), fmt.Errorf("verify child process group: %w", err)
	}
	if group != pid {
		return c.evidence(), fmt.Errorf("verify child process group: got %d, want %d", group, pid)
	}
	if _, err := unixProcessGroupIsAlive(group); err != nil {
		return c.evidence(), fmt.Errorf("verify child process group %d: %w", group, err)
	}
	if err := c.startWatcher(); err != nil {
		return c.evidence(), fmt.Errorf("watch child process group %d: %w", group, err)
	}
	return c.evidence(), nil
}

// startWatcher covers the one exit cleanup cannot: a coordinator killed outright
// (T-430). The watcher blocks on a pipe only the coordinator holds, so the
// kernel wakes it when the coordinator dies, and it kills the child's group. It
// runs in its own group to survive signals sent to either of theirs.
//
// Linux's parent-death signal is no substitute: it reaches only the direct
// child, and it also fires when just the starting thread exits.
func (c *unixLoopChildContainment) startWatcher() error {
	watcher := exec.Command("/bin/sh", "-c", `read -r _; kill -9 -"$1"`, "taskrail-loop-watcher", strconv.Itoa(c.processGroup))
	watcher.Env = []string{}
	watcher.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if _, err := watcher.StdinPipe(); err != nil {
		return err
	}
	if err := watcher.Start(); err != nil {
		return err
	}
	c.watcher = watcher
	return nil
}

// stopWatcher kills the watcher before Wait closes its pipe, so ending it never
// looks like the coordinator's death.
func (c *unixLoopChildContainment) stopWatcher() {
	if c.watcher == nil {
		return
	}
	_ = c.watcher.Process.Kill()
	_ = c.watcher.Wait()
	c.watcher = nil
}

func (c *unixLoopChildContainment) exited(pid int) (bool, int, string, error) {
	var status syscall.WaitStatus
	waited, err := syscall.Wait4(pid, &status, syscall.WNOHANG, nil)
	if err != nil {
		return false, 0, "", err
	}
	if waited == 0 {
		return false, 0, "", nil
	}
	c.leaderReaped = true
	if status.Exited() {
		c.leaderExit = status.ExitStatus()
		return true, c.leaderExit, "", nil
	}
	c.leaderExit = -1
	if status.Signaled() {
		c.leaderSignal = status.Signal().String()
	}
	return true, c.leaderExit, c.leaderSignal, nil
}

func (c *unixLoopChildContainment) signal(err error) string {
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return ""
	}
	status, ok := exitErr.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() {
		return ""
	}
	return status.Signal().String()
}

func (c *unixLoopChildContainment) cleanup() (loopChildContainmentEvidence, error) {
	if c.processGroup == 0 {
		return c.evidence(), nil
	}
	defer c.stopWatcher()
	alive, err := unixProcessGroupIsAlive(c.processGroup)
	if err != nil {
		return c.evidence(), fmt.Errorf("inspect child process group %d: %w", c.processGroup, err)
	}
	if !alive {
		evidence := c.evidence()
		evidence.NormalDrain = true
		return evidence, nil
	}
	// macOS answers EPERM for a group whose members have all exited but are not
	// yet reaped, so only a group that outlasts the grace is a failure (T-461).
	if err := unixKill(-c.processGroup, syscall.SIGTERM); err != nil && err != syscall.ESRCH && err != syscall.EPERM {
		return c.evidence(), fmt.Errorf("terminate child process group %d: %w", c.processGroup, err)
	}
	if !c.waitForGroupExit(loopChildTerminationGrace) {
		if err := unixKill(-c.processGroup, syscall.SIGKILL); err != nil && err != syscall.ESRCH {
			return c.evidence(), fmt.Errorf("force child process group %d: %w", c.processGroup, err)
		}
		if !c.waitForGroupExit(loopChildTerminationGrace) {
			evidence := c.evidence()
			evidence.Survivors = true
			return evidence, fmt.Errorf("child process group %d has survivors", c.processGroup)
		}
		evidence := c.evidence()
		evidence.TerminationRequested = true
		evidence.ForcedTermination = true
		return evidence, nil
	}
	evidence := c.evidence()
	evidence.TerminationRequested = true
	return evidence, nil
}

func (c *unixLoopChildContainment) waitForGroupExit(limit time.Duration) bool {
	deadline := time.Now().Add(limit)
	for {
		c.reapLeader()
		alive, err := unixProcessGroupIsAlive(c.processGroup)
		if err != nil || !alive {
			return err == nil
		}
		// An unreaped leader is a zombie too, but its exit status is still needed.
		if runtime.GOOS == "linux" && c.leaderReaped && linuxGroupHasOnlyZombies(c.processGroup) {
			// Members that keep forking and leaving the group can hide a live one
			// from the scans. This signal ends it, unless another user owns it, and
			// zombies do not notice.
			_ = unixKill(-c.processGroup, syscall.SIGKILL)
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (c *unixLoopChildContainment) reapLeader() {
	if c.leaderReaped {
		return
	}
	_, _, _, _ = c.exited(c.processID)
}

func (c *unixLoopChildContainment) evidence() loopChildContainmentEvidence {
	return loopChildContainmentEvidence{
		Platform:              "unix",
		ProcessGroup:          c.processGroup,
		ObservationLimitation: unixContainmentLimitation,
		leaderReaped:          c.leaderReaped,
		leaderExitCode:        c.leaderExit,
		leaderSignal:          c.leaderSignal,
	}
}

func unixProcessGroupExists(group int) (bool, error) {
	err := syscall.Kill(-group, 0)
	if err == nil || err == syscall.EPERM {
		return true, nil
	}
	if err == syscall.ESRCH {
		return false, nil
	}
	return false, err
}

// linuxGroupHasOnlyZombies reports whether every remaining member has exited
// and only waits for a parent that may never reap it, such as a container's
// PID 1 (T-467). Any doubt means false, so the group still counts as alive.
//
// One scan can miss the child of a member that forks and exits meanwhile. While
// nobody reaps the members, any member alive between two scans that stays in the
// group is new in the second one, even if it has exited by then. So the scans
// must be equal.
func linuxGroupHasOnlyZombies(group int) bool {
	if !linuxProcShowsAllProcesses() {
		return false
	}
	zombies := linuxGroupZombies(group)
	return len(zombies) > 0 && slices.Equal(zombies, linuxGroupZombies(group))
}

// linuxProcShowsAllProcesses rejects a /proc that belongs to another PID
// namespace or hides other users' processes: a live member could be missing.
func linuxProcShowsAllProcesses() bool {
	self, err := os.Readlink(filepath.Join(linuxProcRoot, "self"))
	if err != nil || self != strconv.Itoa(os.Getpid()) {
		return false
	}
	mounts, err := os.ReadFile(filepath.Join(linuxProcRoot, "self", "mountinfo"))
	if err != nil {
		return false
	}
	found := false
	for line := range strings.Lines(string(mounts)) {
		mount, filesystem, _ := strings.Cut(line, " - ")
		if fields := strings.Fields(mount); len(fields) < 5 || fields[4] != "/proc" {
			continue
		}
		if !strings.HasPrefix(filesystem, "proc ") || strings.Contains(filesystem, "hidepid=") {
			return false
		}
		found = true
	}
	return found
}

// linuxGroupZombies lists the group's members, or nothing unless all of them are
// zombies.
func linuxGroupZombies(group int) []int {
	proc, err := os.Open(linuxProcRoot)
	if err != nil {
		return nil
	}
	defer proc.Close()
	var zombies []int
	for {
		// Listing in parts, not all at once, leaves processes of a busy host less
		// time to vanish before they are checked.
		names, err := proc.Readdirnames(64)
		if err == io.EOF {
			return zombies
		}
		if err != nil {
			return nil
		}
		for _, name := range names {
			pid, err := strconv.Atoi(name)
			if err != nil {
				continue
			}
			member, err := syscall.Getpgid(pid)
			// A process that vanished may have been a member that left a child behind.
			if err != nil {
				return nil
			}
			if member != group {
				continue
			}
			if !linuxProcessIsZombie(pid) {
				return nil
			}
			zombies = append(zombies, pid)
		}
	}
}

// linuxProcessIsZombie also requires a single remaining thread, because a
// process whose main thread exited shows state Z while its others still run.
func linuxProcessIsZombie(pid int) bool {
	data, err := os.ReadFile(filepath.Join(linuxProcRoot, strconv.Itoa(pid), "stat"))
	if err != nil {
		return false
	}
	// The command name is parenthesized and may itself contain ") ". The state
	// follows it, and the thread count is 17 fields after the state.
	stat := string(data)
	fields := strings.Fields(stat[strings.LastIndexByte(stat, ')')+1:])
	return len(fields) > 17 && fields[0] == "Z" && fields[17] == "1"
}
