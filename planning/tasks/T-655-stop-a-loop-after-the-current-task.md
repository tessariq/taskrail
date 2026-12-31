---
id: T-655-stop-a-loop-after-the-current-task
title: Stop a loop after the current task
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2026-12-31T19:46:39Z"
---

# T-655-stop-a-loop-after-the-current-task Stop a loop after the current task

## Description

From the v0.5.0 spec review (ADDS-005). An operator can end a sequential loop early only with an
interrupt, which stops the running child and usually reports `child_failed`.

Outcome: an operator can let the current task finish and then stop the loop.

## Acceptance

- After the request, the current task finishes normally, no further task starts, and the outcome is successful and names the reason.
- An interrupt works as before.

## Verification Notes

- Real CLI: request the stop during the first of three tasks, and compare with an interrupt.

## Implementation Notes
