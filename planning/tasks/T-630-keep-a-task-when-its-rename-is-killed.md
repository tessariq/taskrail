---
id: T-630-keep-a-task-when-its-rename-is-killed
title: Keep a task when its rename is killed
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-29T23:02:11Z"
completion_id: "e0a294ccf942996efb6068559f3b7747"
last_verification_id: "674539f74a604b8d631de334cd06cb0d"
last_verification_result: pass
last_verified_at: "2026-12-29T23:02:11Z"
last_verified_completion_id: "e0a294ccf942996efb6068559f3b7747"
---

# T-630-keep-a-task-when-its-rename-is-killed Keep a task when its rename is killed

## Description

Found at 969244d by the acceptance check with the real CLI, and confirmed with `strace`.
`task rename` deletes the old task file before it writes the new one, if the new name sorts after
the old one. `publicationPlan` in `internal/repotx/commit.go` publishes by path. A SIGKILL or a
power loss in between has this effect:

- After the temporary file is written, the only copy is `planning/tasks/.<new-id>.md.repotx-*`.
- Before that, no copy is on disk. This follows from the order of the system calls; it was not
  reproduced.
- For an idle task, `validate` reports a valid state, and `lock status` finds nothing to recover.

The task leaves the plan without a message. Git restores a committed task, but not an uncommitted
edit or a task in local storage. v0.4.0 used one atomic rename and had no such moment. The spec
excludes abrupt process death from the all-or-none promise of a normal transaction, so this is
not a contract violation.

A possible fix: publish the removal last, with the existing `PublishPriority` of a candidate.

Outcome: a killed rename leaves at least one complete, visible copy of the task.

## Acceptance

- A kill at any write of `task rename` leaves the old file, the new file, or both, with every byte of the body, in committed and in local storage.
- If both files stay, `validate` reports it and a documented step resolves it.
- A handled failure still rolls back completely, and other writers that remove files keep their behavior.

## Verification Notes

- Real CLI: kill the rename at each `unlinkat`, `openat`, and `renameat` with `strace -e inject`, once with a new name that sorts later and once with one that sorts earlier.

## Implementation Notes

- 2026-12-29T23:02:10Z: The rename changes the file with the old id last, for a new name and for a file that already has it, so a kill leaves at least one complete task file. docs/commands.md describes how to finish a killed rename. 52,656 kills with the real CLI in both storages lost no task, and the documented steps worked after each.
- 2026-12-29T23:02:11Z: verification pass id 674539f74a604b8d631de334cd06cb0d previous none completion e0a294ccf942996efb6068559f3b7747
