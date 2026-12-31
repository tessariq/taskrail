---
id: T-664-renew-a-loop-permission-after-a-task-edit
title: Renew a loop permission after a task edit
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2026-12-31T21:05:16Z"
---

# T-664-renew-a-loop-permission-after-a-task-edit Renew a loop permission after a task edit

## Description

Idea from the v0.5.0 spec review (ADV-105), reproduced with the real CLI. A loop permission stays in
place when `task author` replaces the whole text of the task. The next unattended loop then runs new
content under a reason that the operator gave for other content.

Outcome: a loop permission does not silently carry over to new task content.

## Acceptance

- After `task author`, `task repoint`, or a dependency edit of an allowed task, Taskrail warns or asks for a new permission. The design decides which.
- Lifecycle notes and `task rename` keep the permission.

## Verification Notes

- Real CLI: allow a task, replace its text, then run `task loop list` and `loop --dry-run`.

## Implementation Notes
