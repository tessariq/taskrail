---
id: T-650-hold-dependents-of-a-failed-task-in-a-loop
title: Hold dependents of a failed task in a loop
status: todo
priority: high
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2026-12-31T19:46:34Z"
---

# T-650-hold-dependents-of-a-failed-task-in-a-loop Hold dependents of a failed task in a loop

## Description

From the v0.5.0 spec review (GAPS-001), reproduced with the real CLI. After `check_failed`,
`completed_unverified`, or `completed_audit_fail`, the task stays completed, and the next loop starts
tasks that depend on it. v0.5.0 documents this limit.

Outcome: an unattended loop does not build on a task whose check or verification failed.

## Acceptance

- After each of the three outcomes, the next loop refuses or skips the dependents and names the reason and the step that clears it.
- A repaired task releases its dependents, and work completed before the upgrade does not block a loop.

## Verification Notes

- Real CLI: two dependent tasks, each of the three outcomes, then a second loop before and after the repair.

## Implementation Notes
