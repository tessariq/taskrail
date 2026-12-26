//go:build unix

package repolock

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// holdRecord takes a kernel lock on a record file, which the owner keeps until it
// releases the record or dies (T-430). A pid cannot prove death: it may be
// reused, and another PID namespace cannot see a live owner's. The kernel drops
// this lock with the owner, however the owner ends. A filesystem without flock
// yields no hold, and then kernelLockFree cannot probe it either.
func holdRecord(file *os.File) (bool, error) {
	if err := flock(file, unix.LOCK_EX); err != nil {
		if flockUnsupported(err) {
			return false, nil
		}
		return false, fmt.Errorf("hold lock %s: %w", file.Name(), err)
	}
	return true, nil
}

// ownerDead reports whether the owner of a delegated record is provably dead.
// Delegate publishes such a record by rename, and unheld only where flock is
// unsupported and this probe fails too, so a free kernel lock is proof.
func ownerDead(path string, _ int) bool { return kernelLockFree(path) }

// kernelLockFree reports whether nobody holds the kernel lock on the record at
// path. A failure to probe leaves that unknown.
func kernelLockFree(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	if flock(file, unix.LOCK_SH) != nil {
		return false
	}
	// A live owner that rotates its grant publishes a new record before it lets
	// go of the old one, so only a record that is still in place counts.
	probed, probedErr := file.Stat()
	current, currentErr := os.Stat(path)
	return probedErr == nil && currentErr == nil && os.SameFile(probed, current)
}

func flock(file *os.File, how int) error {
	for {
		err := unix.Flock(int(file.Fd()), how|unix.LOCK_NB)
		if !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}

func flockUnsupported(err error) bool {
	return errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.ENOSYS)
}
