//go:build unix

package repolock

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// holdRecord takes a kernel lock on a delegated lock record, which the owner
// keeps until it releases the record or dies (T-430). A pid cannot prove death:
// it may be reused, and a child in its own PID namespace cannot see a live
// owner's. The kernel drops this lock with the owner, however the owner ends.
//
// A filesystem without flock yields no hold. ownerDead then fails to probe it
// too and reports the owner's liveness as unknown. Every other failure is an
// error: running unheld where a later probe works would make a live owner look
// dead.
func holdRecord(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open lock %s to hold it: %w", path, err)
	}
	if err := flock(file, unix.LOCK_EX); err != nil {
		_ = file.Close()
		if flockUnsupported(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("hold lock %s: %w", path, err)
	}
	// Linux SMB mounts enforce flock against every other descriptor, which would
	// leave the record unreadable to delegates and to its owner's release.
	if _, err := os.ReadFile(path); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("lock %s is unreadable while held; this filesystem cannot host a delegated lock: %w", path, err)
	}
	return file, nil
}

// ownerDead reports whether the owner's kernel lock on the record is provably
// gone. Any other failure to probe leaves liveness unknown, which is not death.
func ownerDead(path string, _ int) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	return flock(file, unix.LOCK_SH) == nil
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
