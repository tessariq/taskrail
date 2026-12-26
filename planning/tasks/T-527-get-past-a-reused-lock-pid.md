---
id: T-527-get-past-a-reused-lock-pid
title: Get past a lock whose PID was reused
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-26T15:10:30Z"
completion_id: "3bfc6858ef8baa02b80c2d2695fd9e75"
last_verification_id: "a2516808c8706991af2bf596569141ba"
last_verification_result: pass
last_verified_at: "2026-12-26T15:10:30Z"
last_verified_completion_id: "3bfc6858ef8baa02b80c2d2695fd9e75"
---

# T-527-get-past-a-reused-lock-pid Get past a lock whose PID was reused

## Description

Bug, reproduced on Linux with the real CLI by the review of T-506; older than that
task. `lock status`, `lock clear`, and `recover --take-over-lock` take the owner for
alive when any process on this host has the recorded PID. After a crash and a reboot,
or in a restarted container with the same hostname, an unrelated process can have it.
Then `lock status` says to wait until that process has finished, both recovery
commands refuse with `lock_held`, and every writer in all linked worktrees stays
blocked. An unreaped, killed coordinator has the same effect until it is reaped.

No data is lost. The only ways out are to end that process or to move the lock file by
hand, which no message says. T-466 covers the opposite error, a live owner that is not
visible in another PID namespace.

Outcome: a lock whose owner is provably gone can be cleared although its PID is in use.

## Acceptance

- `lock clear` and `recover --take-over-lock` accept a lock when the process that has its PID provably started after the lock, or is a zombie.
- A live owner still refuses with `lock_held`, and so does one whose start cannot be determined.
- `lock status` prints the command that these rules accept.

## Verification Notes

- Process test in `internal/repolock`: a record with an old `started_at` and the PID of a newer live process, and one with an unreaped child.
- Real CLI: kill a loop coordinator without reaping it, then run exactly what `lock status` prints.

## Implementation Notes

- 2026-12-26T15:10:30Z: lock clear, recover --take-over-lock, and lock status get past a PID in use when nobody holds the kernel lock on the record and the process is a zombie or started after the lock. Every writer now takes that lock before its record is visible. Owners that cannot be proven gone, including ordinary writers on network and FUSE mounts on Linux, still refuse, and lock status names a manual step. T-530 holds the rest.
- 2026-12-26T15:10:30Z: verification pass id a2516808c8706991af2bf596569141ba previous none completion 3bfc6858ef8baa02b80c2d2695fd9e75
