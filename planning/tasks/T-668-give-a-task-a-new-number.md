---
id: T-668-give-a-task-a-new-number
title: Give a task a new number
status: todo
priority: medium
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:14:14Z"
---

# T-668-give-a-task-a-new-number Give a task a new number

## Description

From the v0.5.0 spec review (ADDS-201, GAPS-202), reproduced with the real CLI; v0.4.0 has the same
problem. Two branches can each create a task with the same number. Git merges them without a
conflict, `validate` then fails, and loops refuse to run. `repair` and `task rename` do not help.
v0.5.0 documents the repair by hand, which is easy to get wrong: the old ID of a blocked task stays
in `STATE.md`, and `validate` does not notice.

The maintainer decided on 2026-12-31 to add a command in v0.6.0. The v0.6.0 spec excludes new
numbers outside the upgrade to layout 3, so its text has to change first.

Outcome: one command repairs two tasks with the same number.

## Acceptance

- The v0.6.0 spec allows this repair and states its limits.
- The command gives one named task the next free number and changes its file name, `id`, heading, the dependencies on it, and `STATE.md` in one transaction, for open, blocked, active, and finished tasks. It has `--dry-run` and `--json`, and refuses delegated loop children.
- The violation of `validate` names the command.

## Verification Notes

- Real CLI: merge two branches with the same number, in each of the four states and with a dependent task, then repair and run `validate`, `next`, and a loop preview.

## Implementation Notes
