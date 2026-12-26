---
id: T-531-read-local-head-drift-from-the-discovered-worktree
title: Read local head drift from the discovered worktree
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies:
    - T-507-warn-about-local-head-drift
updated_at: "2026-12-26T15:59:50Z"
---

# T-531-read-local-head-drift-from-the-discovered-worktree Read local head drift from the discovered worktree

## Description

`local status` and the `local_head_drift` warning read the branch and `HEAD` with the
exported Git variables. Two wrong answers remain after T-507:

- A hook in a linked worktree gets `GIT_DIR` of that worktree. If it changes to the main
  worktree and runs Taskrail there, both report the branch of the linked worktree as
  drift. Reproduced with a `post-commit` hook. The existing guard sees only that both
  worktrees share one Git directory.
- If only one of the two Git reads fails, or Ctrl-C ends it, both call `HEAD` detached or
  unborn. Reproduced with a `git` wrapper.

Since T-537 the warning appears only when the `HEAD` that was read lacks the origin commit
or looks unborn. `local status` still shows both wrong answers in every case.

This is rare in normal use. It loses no work, blocks nothing, and changes no exit code;
the user reads one wrong advisory line.

Outcome: a reported drift is always about the worktree that Taskrail discovered, and a
failed Git read is never reported as a detached or unborn `HEAD`.

## Acceptance

- With `GIT_DIR` of another worktree of the same repository, neither command reports that worktree's `HEAD` as the current one.
- With `GIT_DIR` of the discovered worktree, as in its own hooks, drift is reported as without the variable.
- A failed read of the branch or `HEAD` gives no warning, and `local status` refuses; `local status` still reports a real detached or unborn `HEAD`.

## Verification Notes

- Extend `TestLocalHeadDriftFollowsLocalStatus` with a linked worktree's `GIT_DIR` and a `git` that fails one read.

## Implementation Notes
