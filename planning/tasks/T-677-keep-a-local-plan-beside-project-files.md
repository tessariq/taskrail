---
id: T-677-keep-a-local-plan-beside-project-files
title: Keep a local plan beside project files
status: todo
priority: high
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:42:53Z"
---

# T-677-keep-a-local-plan-beside-project-files Keep a local plan beside project files

## Description

From the v0.5.0 spec review (ADV-302), reproduced with the real CLI. If a merge or pull brings project
files into `specs/` or `planning/`, every command that needs an existing local plan refuses with
`mixed committed/local Taskrail state`, also `local promote`. The plan stays on disk.
`docs/commands.md` explains two tested ways out. T-548 covers only the message when a plan starts.

Outcome: project files that arrive later do not stop a local plan.

## Acceptance

- The v0.6.0 spec says how a local plan and project files in these directories live side by side.
- After such a merge, the commands that read and change the plan work, or the refusal names a step that works and keeps the plan private.
- A real mix of a committed and a local plan is still refused.

## Verification Notes

- Real CLI: start a local plan, merge a commit that adds `specs/api.md`, then one that adds `planning/notes.md`, and run `validate`, `next`, `task new`, and `local promote`.

## Implementation Notes
