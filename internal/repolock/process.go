package repolock

import "time"

// startMargin covers started_at having whole seconds and Linux counting process
// starts in hundredths.
const startMargin = 2 * time.Second

// process is what this host reports about one pid.
type process struct {
	// exited is true for a process that only remains because nobody collected
	// its exit status.
	exited  bool
	started time.Time
}

// pidReused reports whether the process that has the recorded pid is provably
// not the running owner: it has exited, or it started after the lock (T-527).
// An unreadable process or a start close to the lock proves nothing.
//
// Linux derives the start from the current clock, so setting the clock forward
// makes a live owner look newer than its lock. The answer therefore counts only
// together with a kernel lock that a live owner would hold.
func (o Owner) pidReused() bool {
	proc, ok := inspectProcess(o.PID)
	if !ok {
		return false
	}
	startedAt, err := time.Parse(time.RFC3339, o.StartedAt)
	return proc.exited || err == nil && proc.started.After(startedAt.Add(startMargin))
}

// ownerStartedAt is the started_at of a lock that pid takes now. A clock set
// back since the process started must not date the lock before its own owner:
// macOS and Windows record process starts once, so pidReused would call that
// owner dead.
func ownerStartedAt(pid int) time.Time {
	now := time.Now()
	if own, ok := inspectProcess(pid); ok && own.started.After(now) {
		return own.started
	}
	return now
}
