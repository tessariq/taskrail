---
id: T-508-name-init-in-uninitialized-repositories
title: Name the init commands in uninitialized repositories
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T03:25:30Z"
---

# T-508-name-init-in-uninitialized-repositories Name the init commands in uninitialized repositories

## Description

Bug, reproduced at 13417a4 by the final acceptance check. In a repository without
Taskrail, read-only commands print `read state file planning/STATE.md: no such file
or directory`. The spec requires them to fail without writes and to name
`taskrail init --local`.

Outcome: a new user learns from the first error how to start.

## Acceptance

- Read-only commands that need an initialized repository fail without writes, with the code that the machine companion assigns, and name `taskrail init` and `taskrail init --local`.
- `validate` keeps the behavior that the machine companion defines for it, and its text output names the same commands.
- A repository that was initialized and lost files is still reported as damaged, not as new.

## Verification Notes

- Real CLI: every read-only command in a new Git repository, in text and JSON, and in a repository whose `STATE.md` was deleted.

## Implementation Notes
