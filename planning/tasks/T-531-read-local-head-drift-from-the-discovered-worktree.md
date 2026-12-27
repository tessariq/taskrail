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

`local status` and the `local_head_drift` warning read the branch and `HEAD` with two Git
calls. If only one of them fails, or Ctrl-C ends it, both call `HEAD` detached or unborn.
Reproduced with a `git` wrapper. The other case of this task, `GIT_DIR` of another worktree,
was fixed by T-542.

Since T-537 the warning appears only when the `HEAD` that was read lacks the origin commit
or looks unborn. `local status` still shows the wrong answer in every case.

This is rare in normal use. It loses no work, blocks nothing, and changes no exit code;
the user reads one wrong advisory line.

Outcome: a failed Git read is never reported as a detached or unborn `HEAD`.

## Acceptance

- A failed read of the branch or `HEAD` gives no warning, and `local status` refuses; `local status` still reports a real detached or unborn `HEAD`.

## Verification Notes

- Extend `TestLocalHeadDriftFollowsLocalStatus` with a `git` that fails one read.

## Implementation Notes
