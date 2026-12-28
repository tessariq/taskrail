---
id: T-582-name-worktree-unlock-with-an-old-git
title: Name git worktree unlock with Git before 2.31
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-28T01:43:01Z"
---

# T-582-name-worktree-unlock-with-an-old-git Name git worktree unlock with Git before 2.31

## Description

Found while testing old Git versions for T-572. If a locked worktree was deleted,
`local promote` refuses and says to run `git worktree unlock` and then `git worktree prune`.
It learns about the lock from `git worktree list --porcelain`, which prints it only since Git
2.31. With an older Git the message names only `git worktree prune`. That command keeps the
record of a locked worktree, so the next promotion refuses with the same message.

Ubuntu 20.04 (2.25.1) and Debian 11 (2.30.2) ship such a Git. Nothing is lost, but the user
gets no step that works.

Outcome: the message names a step that works for a locked worktree with every Git version that
Taskrail supports.

## Acceptance

- With Git 2.30 and a deleted, locked worktree, the refusal of `local promote` names
  `git worktree unlock` before `git worktree prune`. After both commands the promotion works.
- For a worktree that is not locked, the message does not change.

## Verification Notes

- Real CLI with Git 2.30.9 and a current one: add a worktree, lock it, delete its directory,
  run `local promote`, follow the message, and run it again.

## Implementation Notes
