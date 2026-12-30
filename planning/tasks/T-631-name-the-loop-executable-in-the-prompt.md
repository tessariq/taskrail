---
id: T-631-name-the-loop-executable-in-the-prompt
title: Name the loop executable in the implementation prompt
status: todo
priority: high
spec_ref: specs/v0.5.0.md#task-implementation-prompt
dependencies: []
updated_at: "2026-12-30T00:29:14Z"
---

# T-631-name-the-loop-executable-in-the-prompt Name the loop executable in the implementation prompt

## Description

Found by the T-174 gate check and reproduced with the real CLI at 11e7d29. The built-in
`task-implementation` prompt says to use "the repository's documented Taskrail binary invocation".
It never names `$TASKRAIL`. A loop child that runs `taskrail start` from `PATH` is refused with
`running executable does not match TASKRAIL`, even if it is the same binary, and the loop ends as
`child_failed`. `docs/loop.md` only says that the agent "can" use `$TASKRAIL`.

Outcome: a loop child that follows the built-in prompt literally uses the executable that the loop accepts.

## Acceptance

- The prompt tells the agent to run every Taskrail command through `$TASKRAIL` when the variable is set and not empty, and otherwise as the repository documents.
- The prompt stays correct when a person renders it outside a loop.
- `docs/loop.md` says "must" where a loop child has no other choice. Integration children, whose `$TASKRAIL` is empty, stay described correctly.

## Verification Notes

- Real CLI: a scripted child that takes its command from the rendered prompt completes a sequential loop and a parallel worker, in committed and local storage. The control with `taskrail` from `PATH` is still refused.

## Implementation Notes
