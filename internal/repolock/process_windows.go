package repolock

import (
	"time"

	"golang.org/x/sys/windows"
)

// holdsAreVisible need not judge the filesystem: a process start is recorded once
// here, and ownerStartedAt never dates a lock before it, so pidReused alone never
// takes a live owner for gone.
func holdsAreVisible(string) bool { return true }

func inspectProcess(pid int) (process, bool) {
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return process{}, false
	}
	defer windows.CloseHandle(handle)
	status, err := windows.WaitForSingleObject(handle, 0)
	if err != nil {
		return process{}, false
	}
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &created, &exited, &kernel, &user); err != nil {
		return process{}, false
	}
	return process{exited: status == windows.WAIT_OBJECT_0, started: time.Unix(0, created.Nanoseconds())}, true
}
