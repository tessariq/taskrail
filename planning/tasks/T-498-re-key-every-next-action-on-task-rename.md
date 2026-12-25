---
id: T-498-re-key-every-next-action-on-task-rename
title: Re-key every next action on task rename
status: todo
priority: low
spec_ref: specs/v0.5.0.md#canonical-transition-order
dependencies:
    - T-494-keep-state-valid-when-the-last-verified-task-is
    - T-459-rekey-active-next-action-on-rename
updated_at: "2026-12-25T21:05:02Z"
---

# T-498-re-key-every-next-action-on-task-rename Re-key every next action on task rename

## Description

Bug, reproduced on Linux with the real CLI while fixing T-494; older than that
task. After `verify --result fail` and `task rename`, `next_action` in `STATE.md`
still says `Resolve verification findings for <old-id>`, although that task no
longer exists. From reading the code, `Start task <id>: <title>` and
`Review follow-up task <id>` stay on the old ID as well. T-454 covers the blocker
action and T-459 the two actions of an active task.

It happens in normal use. The repository stays valid and no work is lost; the
state only points at a wrong ID until the next command replaces it.

Outcome: a rename moves every next action that Taskrail wrote for the task.

## Acceptance

- Renaming a task moves an exact `Resolve verification findings for <id>`, `Review follow-up task <id>`, or `Start task <id>: <title>` to the new ID.
- Any other next action stays unchanged, also one for an ID that starts with the old ID.
- The dry run writes nothing, and `repair` proposes no change after the rename.

## Verification Notes

- Extend the rename tests with one case for each action and one for a longer ID.

## Implementation Notes
