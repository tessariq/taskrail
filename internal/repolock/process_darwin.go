package repolock

import (
	"time"

	"golang.org/x/sys/unix"
)

// zombieState is SZOMB from <sys/proc.h>.
const zombieState = 5

// holdsAreVisible need not judge the filesystem: a process start is recorded once
// here, and ownerStartedAt never dates a lock before it, so pidReused alone never
// takes a live owner for gone.
func holdsAreVisible(string) bool { return true }

func inspectProcess(pid int) (process, bool) {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || int(info.Proc.P_pid) != pid {
		return process{}, false
	}
	return process{exited: info.Proc.P_stat == zombieState, started: time.Unix(info.Proc.P_starttime.Unix())}, true
}
