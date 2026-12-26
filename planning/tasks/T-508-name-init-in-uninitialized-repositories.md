---
id: T-508-name-init-in-uninitialized-repositories
title: Name the init commands in uninitialized repositories
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T17:38:57Z"
completion_id: "12eb285dbf1ce2a906a1c9d4fc354e40"
last_verification_id: "337ae7cb2832aa3c8f85ebf5777e7cff"
last_verification_result: pass
last_verified_at: "2026-12-26T17:38:57Z"
last_verified_completion_id: "12eb285dbf1ce2a906a1c9d4fc354e40"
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

- 2026-12-26T17:38:56Z: Commands that need a plan and do not bootstrap refuse a new repository with not_initialized and name both init commands. Traces on disk, in the index, in HEAD, or in the Git exclude file mark a repository as damaged, which gets no init advice. A project's own specs or planning directory gets a conditional message. prompt list/show and lock status still succeed. T-533 to T-536 hold older problems found on the way.
- 2026-12-26T17:38:57Z: verification pass id 337ae7cb2832aa3c8f85ebf5777e7cff previous none completion 12eb285dbf1ce2a906a1c9d4fc354e40
