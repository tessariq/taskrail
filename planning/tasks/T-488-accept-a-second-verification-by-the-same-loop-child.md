---
id: T-488-accept-a-second-verification-by-the-same-loop-child
title: Accept a second verification by the same loop child
status: completed
priority: high
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-470-explain-every-stopped-loop-in-the-result-file
updated_at: "2026-12-25T10:30:24Z"
completion_id: "7f370cd2630b8d733f35fe1bba71c66d"
last_verification_id: "2ee3cba439f7a88b3e9f20fe63f0cde0"
last_verification_result: pass
last_verified_at: "2026-12-25T10:30:24Z"
last_verified_completion_id: "7f370cd2630b8d733f35fe1bba71c66d"
---

# T-488-accept-a-second-verification-by-the-same-loop-child Accept a second verification by the same loop child

## Description

Bug, reproduced on Linux with the real CLI at 4c1d20b while reviewing T-470. If a
loop child runs `taskrail verify` twice on its task, the loop rejects the task even
when both results are `pass` and the work is committed. It ends with
`invalid_postflight`, `selected_task_mutation`, and `integrity_violation`, although
the lifecycle candidate is `completed_pass`.

The second `verify` adds `last_verification_previous_id` after the other
verification fields. `validSelectedTaskMutation` rebuilds the file from its state
before the child, which puts the field right after `last_verification_id`, and then
compares bytes. Moving that one line in the task file makes the loop accept it.

A pass followed by a failed audit takes the same path, so `completed_audit_fail`,
which the spec lists as an outcome, cannot be reached with the real commands.

## Acceptance

- A loop child that verifies its completed task with `pass` twice delivers it as `completed_pass`, in sequential and parallel loops.
- A child that verifies `pass` and then `fail` ends as `completed_audit_fail`.
- A change to the selected task outside its lifecycle fields is still `selected_task_mutation`.

## Verification Notes

- Run a one-task loop whose child runs `start`, `complete`, `verify --result pass` twice, and commits. Repeat with a final `verify --result fail`.
- Repeat with an edited title, which must stay rejected.

## Implementation Notes

- 2026-12-25T10:30:23Z: The loop replays the real complete and verify writes instead of assuming one field order, and accepts rework reports from before completion through their predecessor chain.
- 2026-12-25T10:30:24Z: verification pass id 2ee3cba439f7a88b3e9f20fe63f0cde0 previous none completion 7f370cd2630b8d733f35fe1bba71c66d
