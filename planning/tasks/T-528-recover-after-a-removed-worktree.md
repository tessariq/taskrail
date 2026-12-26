---
id: T-528-recover-after-a-removed-worktree
title: Recover after the changed worktree was removed
status: todo
priority: low
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-26T13:55:40Z"
---

# T-528-recover-after-a-removed-worktree Recover after the changed worktree was removed

## Description

Bug, reproduced on Linux with the real CLI by the review of T-506; older than that
task. A durable transaction binds its files to the worktree that it changed, but its
record in the Git common directory blocks all linked worktrees. If a writer is killed
after it wrote its journal in a linked worktree and that worktree is then removed,
`recover` refuses in every other worktree, `lock clear` refuses because a transaction
is retained, and every command stops with `recovery_pending`.

`lock status` says since T-506 that no command can finish the transaction. The user has
to move the transaction and the lock away by hand. The files that it changed went with
the worktree, except files in the Git common directory such as `info/exclude`.

Outcome: an operator can release a transaction whose worktree no longer exists.

## Acceptance

- After the worktree is removed, one documented command releases the transaction from another worktree, and the next writer runs.
- It keeps the retained originals and names their location.
- It refuses while the worktree exists or was only moved, and reports each file outside the worktree that is not in its original state.

## Verification Notes

- Real CLI: kill a workflow publication in a linked worktree in phase `publishing`, run `git worktree remove --force`, then follow `lock status` in the main worktree. Repeat with `git worktree move`.

## Implementation Notes
