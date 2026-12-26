//go:build windows

package repolock

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// holdRecord holds nothing on Windows, where an open handle would block
// replacing and removing the record. Kill-on-close jobs already end a dead
// loop's children there, so the pid probe only backs that up.
func holdRecord(*os.File) (bool, error) { return false, nil }

// kernelLockFree has nothing to add to pidReused here. Windows records a process
// start once, and ownerStartedAt never dates a lock before it, so no clock change
// makes a live owner look newer than its lock.
func kernelLockFree(string) bool { return true }

// ownerDead accepts two proofs: no process has the pid, or the one that does has
// exited and only lingers because something still holds a handle to it. Any other
// failure leaves liveness unknown, which is not death.
func ownerDead(_ string, pid int) bool {
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	defer windows.CloseHandle(handle)
	status, err := windows.WaitForSingleObject(handle, 0)
	return err == nil && status == windows.WAIT_OBJECT_0
}
