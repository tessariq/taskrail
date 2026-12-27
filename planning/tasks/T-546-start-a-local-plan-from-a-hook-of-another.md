---
id: T-546-start-a-local-plan-from-a-hook-of-another
title: Start a local plan from a hook of another repository
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies:
    - T-542-start-a-local-plan-in-a-nested-worktree
updated_at: "2026-12-27T03:13:33Z"
---

# T-546-start-a-local-plan-from-a-hook-of-another Start a local plan from a hook of another repository

## Description

Bug, reproduced on Linux with the real CLI while working on T-542; older than that task.
T-542 made a start work when a hook of another worktree of the same repository runs it. One
case remains. A linked worktree and a submodule export `GIT_DIR` to their hooks. If such a
hook changes to another repository without a plan, inside, outside, or around the first one,
`init --local` and implicit starts such as `next` refuse with `effective Git exclusion
<path> is not the one of the shared Git directory`. Most read-only commands report a missing
`planning/STATE.md`. No message names the variable or a step.

This is rare in normal use: it needs a hook that runs Taskrail in another repository. It
loses no work, writes nothing to the wrong repository, and reports no false success. It
blocks only the start inside the hook. The same command works outside the hook, or in a
subshell that first runs `unset $(git rev-parse --local-env-vars)`.

Outcome: a local plan starts in the discovered worktree whatever repository a hook exports,
or the refusal names the variable and a step that works.

## Acceptance

- In the case above, `init --local` and an implicit start succeed in the discovered worktree, or the refusal and the read-only commands name a step that works.
- The exclude file and the index of the exporting repository stay unchanged.
- `loop` still refuses an environment that selects another repository.

## Verification Notes

- Real CLI: run `status`, `next`, and `init --local` in a `pre-commit` hook of a linked worktree that changes to another repository, once inside and once outside the first one, and in a hook of a submodule that changes to its superproject.

## Implementation Notes
