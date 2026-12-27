---
id: T-566-show-local-status-after-a-move
title: Show local status after a repository was moved
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-27T08:26:31Z"
---

# T-566-show-local-status-after-a-move Show local status after a repository was moved

## Description

Found at e8ee27a on Linux by the acceptance check with the real CLI. After the repository or a worktree was moved, or in a copy made with
`cp -a`, `local status` refuses with `local origin does not match the effective Git worktree`.
The documentation says that it reports every drift in its result. The message names no step.
`validate`, `next`, `task new`, and promotion still work, and nothing is lost.

Outcome: `local status` works after a move and says what changed.

## Acceptance

- After `mv`, `git worktree move`, and `cp -a`, `local status` reports the plan and the changed location.
- The documentation says what a moved plan loses, such as the drift warning, and how to restore it.

## Verification Notes

- Real CLI: run `local status` with and without `--json` after each kind of move.

## Implementation Notes
