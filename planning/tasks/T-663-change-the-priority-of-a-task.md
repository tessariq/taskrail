---
id: T-663-change-the-priority-of-a-task
title: Change the priority of a task
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2026-12-31T21:05:15Z"
---

# T-663-change-the-priority-of-a-task Change the priority of a task

## Description

Idea from the v0.5.0 spec review (ADDS-104). `task new` accepts `--priority`, but no command changes
it later. An operator edits frontmatter by hand, and an agent that follows the skill rules has no
way at all, especially with a local plan.

Outcome: one command changes the priority of an open task.

## Acceptance

- The command takes a full task ID and `high`, `medium`, or `low`, supports `--dry-run` and `--json`, keeps all other bytes of the task, and projects `STATE.md` again.
- It refuses finished tasks and delegated loop children.

## Verification Notes

- Real CLI: change the priority of one of two tasks and compare `next` before and after, in committed and local storage.

## Implementation Notes
