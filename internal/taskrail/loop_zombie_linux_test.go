package taskrail

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Under a PID 1 that never reaps, a killed descendant stays a zombie in the
// child's group. A subreaper that does not reap leaves the same group behind
// without needing privileges (T-467).
func TestLoopLaunchChildIgnoresUnreapedZombies(t *testing.T) {
	const zombie = `sleep 5 & echo $! >"$0.zombie"; `
	for name, tc := range map[string]struct {
		script    string
		survivors bool
	}{
		"only zombies":           {zombie, false},
		"zombie and live member": {zombie + `sleep 5 & echo $! >"$0.survivor"`, true},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "child")
			pid := func() int { return readPID(t, path+".zombie") }
			group := adoptOrphans(t)
			shortenLoopChildGrace(t, 500*time.Millisecond)
			// Like a member owned by another user, the live one gets no signal,
			// yet signaling the group succeeds.
			replaceUnixKill(t, func(_ int, signal syscall.Signal) error { return syscall.Kill(pid(), signal) }, path)

			execution, err := launchLoopChild(loopChildLaunch{Command: []string{"/bin/sh", "-c", tc.script, path}, RepositoryRoot: t.TempDir()})
			*group = execution.PID
			if err != nil {
				t.Fatal(err)
			}
			if err := syscall.Kill(pid(), 0); err != nil {
				t.Fatalf("the descendant left no zombie, so this proves nothing: %v", err)
			}
			if got := execution.Containment; execution.Failed() != tc.survivors || got.Survivors != tc.survivors || got.ForcedTermination {
				t.Fatalf("launchLoopChild = %+v, want survivors = %t without forced termination", execution, tc.survivors)
			}
		})
	}
}

// Only complete evidence may end a group: a wrong answer would let a process
// that can still write go unnoticed (T-467).
func TestUnixProcessGroupEndsOnlyOnCompleteEvidence(t *testing.T) {
	group, member := zombieGroupMember(t)
	stat := func(state, threads string) string {
		return member + " (a) S (b) " + state + " 1 " + strconv.Itoa(group) + strings.Repeat(" 0", 14) + " " + threads + " 0\n"
	}
	type evidence struct {
		self, mountOptions, stat string
		leaderReaped, vanished   bool
	}
	for name, weaken := range map[string]func(*evidence){
		"complete":                func(*evidence) {},
		"live state":              func(e *evidence) { e.stat = stat("S", "1") },
		"exited main thread only": func(e *evidence) { e.stat = stat("Z", "2") },
		"unreadable state":        func(e *evidence) { e.stat = "" },
		"unreaped leader":         func(e *evidence) { e.leaderReaped = false },
		"vanished process":        func(e *evidence) { e.vanished = true },
		"hidden processes":        func(e *evidence) { e.mountOptions = "rw,hidepid=invisible" },
		"not mounted":             func(e *evidence) { e.mountOptions = "" },
		"another PID namespace":   func(e *evidence) { e.self = member },
	} {
		t.Run(name, func(t *testing.T) {
			e := evidence{self: strconv.Itoa(os.Getpid()), mountOptions: "rw", stat: stat("Z", "1"), leaderReaped: true}
			weaken(&e)
			root := t.TempDir()
			mounts := ""
			if e.mountOptions != "" {
				mounts = "22 20 0:19 / /proc rw,nosuid shared:5 - proc proc " + e.mountOptions + "\n"
			}
			writeFile(t, filepath.Join(root, e.self, "mountinfo"), mounts)
			if err := os.Symlink(e.self, filepath.Join(root, "self")); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(root, member), 0o755); err != nil {
				t.Fatal(err)
			}
			if e.stat != "" {
				writeFile(t, filepath.Join(root, member, "stat"), e.stat)
			}
			if e.vanished {
				// The real leader is reaped, so its PID is free of any process.
				if err := os.Mkdir(filepath.Join(root, strconv.Itoa(group)), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			original := linuxProcRoot
			linuxProcRoot = root
			t.Cleanup(func() { linuxProcRoot = original })

			cleanup := unixLoopChildContainment{processGroup: group, processID: group, leaderReaped: e.leaderReaped}
			if ended := cleanup.waitForGroupExit(0); ended != (name == "complete") {
				t.Fatalf("group ended = %t", ended)
			}
		})
	}
}

// A chain in which every process forks a successor and exits always has one live
// member, which a scan can miss while it sees only the exited ones (T-467).
func TestUnixProcessGroupOutlivesForkChain(t *testing.T) {
	group := adoptOrphans(t)
	path := filepath.Join(t.TempDir(), "done")
	chain := exec.Command("/bin/sh", "-c", `link() { if [ "$1" = 0 ]; then : >"$0"; else link $(($1 - 1)) & fi; }; link 300`, path)
	chain.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := chain.Run(); err != nil {
		t.Fatal(err)
	}
	*group = chain.Process.Pid
	cleanup := unixLoopChildContainment{processGroup: *group, leaderReaped: true}
	for deadline := time.Now().Add(time.Minute); !cleanup.waitForGroupExit(0); {
		if time.Now().After(deadline) {
			t.Fatal("the group never ended")
		}
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the group counted as ended before its last member ran: %v", err)
	}
}

// zombieGroupMember leaves a group whose reaped leader left one zombie behind.
func zombieGroupMember(t *testing.T) (int, string) {
	t.Helper()
	group := adoptOrphans(t)
	path := filepath.Join(t.TempDir(), "zombie")
	leader := exec.Command("/bin/sh", "-c", `sleep 5 & echo $! >"$0"`, path)
	leader.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := leader.Run(); err != nil {
		t.Fatal(err)
	}
	*group = leader.Process.Pid
	pid := readPID(t, path)
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	return *group, strconv.Itoa(pid)
}

// adoptOrphans makes this process inherit orphans, as a container's PID 1 does.
// Cleanup reaps the group the caller stores.
func adoptOrphans(t *testing.T) *int {
	t.Helper()
	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	group := new(int)
	t.Cleanup(func() {
		_ = unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 0, 0, 0, 0)
		for *group > 0 {
			if _, err := syscall.Wait4(-*group, nil, 0, nil); err != nil && err != syscall.EINTR {
				return
			}
		}
	})
	return group
}

func readPID(t *testing.T, path string) int {
	t.Helper()
	pid, err := strconv.Atoi(strings.TrimSpace(string(readBytes(t, path))))
	if err != nil {
		t.Fatal(err)
	}
	return pid
}
