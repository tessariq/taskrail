---
id: T-588-name-git-commands-a-loop-refuses
title: Name the Git commands that a loop does not accept
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-28T04:04:10Z"
---

# T-588-name-git-commands-a-loop-refuses Name the Git commands that a loop does not accept

## Description

Found at 1335f4f with the real CLI. The integrity check of a loop refuses finished work after
ordinary Git commands, and neither the documentation nor the built-in prompt warns about it:

- In a child, `git fetch`, a whole-index `git reset`, `git stash` with `pop`, and
  `git reset --soft` leave `FETCH_HEAD` or `ORIG_HEAD`, so the task ends as `invalid_postflight`.
- A `git fetch` by the user in the source repository during a run stops the loop in the same
  way, or as `source_drift` in a parallel loop.

This follows the spec, which compares every root ref candidate. No work is lost.

Outcome: an agent and a user know which Git commands a loop does not accept.

## Acceptance

- The task prompt and `docs/loop.md` name these commands, or the spec accepts their files.
- The refusal names the file and the command that usually writes it.

## Verification Notes

- Real CLI: run each command in a child and in the source during a run.

## Implementation Notes
