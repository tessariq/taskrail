---
id: T-660-notice-changed-git-hooks-in-a-loop
title: Notice changed Git hooks in a loop
status: todo
priority: medium
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2026-12-31T21:05:11Z"
---

# T-660-notice-changed-git-hooks-in-a-loop Notice changed Git hooks in a loop

## Description

From the v0.5.0 spec review (ADV-101), reproduced with the real CLI. A sequential loop compares
Git configuration before and after each child, but not the hook files. A child can delete a
`pre-commit` hook or add one, the task ends as `completed_pass`, and the change applies to later
tasks and to the operator's own commits. v0.5.0 documents this limit.

Outcome: a sequential loop refuses a child that changed the repository's Git hooks.

## Acceptance

- Adding, changing, replacing, or deleting an entry of the hooks directory that Git uses for the repository ends the task as `invalid_postflight` and names the file.
- Hooks that a tool of the project installs again with the same content do not stop a loop.
- The design says what holds for a hooks directory inside the worktree, which a task may change on purpose.

## Verification Notes

- Real CLI: one child per change above, with and without `core.hooksPath`, each with a control.

## Implementation Notes
