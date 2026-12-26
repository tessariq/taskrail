package repolock

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// procTick is the unit of the times in /proc/<pid>/stat, which is 1/100 second
// on every Linux platform that Go supports.
const procTick = 10 * time.Millisecond

// zfsMagic is missing from the unix package.
const zfsMagic = 0x2fc12fc1

// holdsAreVisible reports whether the record at path is on a local filesystem
// where a hold taken before publication shows on the published record. An SMB
// record is published unheld, some FUSE filesystems give the linked name another
// inode, and a network lock can fail once and work later. A live owner could look
// gone there after a clock change, so only the filesystems listed here count.
func holdsAreVisible(path string) bool {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return false
	}
	switch uint32(stat.Type) {
	case unix.EXT4_SUPER_MAGIC, unix.XFS_SUPER_MAGIC, unix.BTRFS_SUPER_MAGIC, unix.F2FS_SUPER_MAGIC,
		unix.TMPFS_MAGIC, unix.OVERLAYFS_SUPER_MAGIC, zfsMagic:
		return true
	}
	return false
}

func inspectProcess(pid int) (process, bool) {
	// A /proc of another PID namespace describes other processes.
	if self, err := os.Readlink("/proc/self"); err != nil || self != strconv.Itoa(os.Getpid()) {
		return process{}, false
	}
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return process{}, false
	}
	// The command name before the last parenthesis can hold anything. The state
	// follows it as field 3, and the start time is field 22.
	fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
	if len(fields) < 20 {
		return process{}, false
	}
	ticks, err := strconv.ParseInt(fields[19], 10, 64)
	if err != nil {
		return process{}, false
	}
	// The start counts from boot on this clock, in a time namespace as well.
	// Container tools can replace /proc/uptime and /proc/stat, but not the clock.
	var sinceBoot unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &sinceBoot); err != nil {
		return process{}, false
	}
	age := time.Duration(sinceBoot.Nano()) - time.Duration(ticks)*procTick
	return process{exited: fields[0] == "Z" || fields[0] == "X", started: time.Now().Add(-age)}, true
}
