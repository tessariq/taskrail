---
id: T-649-author-a-task-without-implementation-notes
title: Author a task without Implementation Notes
status: todo
priority: low
spec_ref: specs/v0.5.0.md#outcome-focused-task-authoring
dependencies: []
updated_at: "2026-12-31T19:03:54Z"
---

# T-649-author-a-task-without-implementation-notes Author a task without Implementation Notes

## Description

Found by the acceptance check at 617cfb64 with the real CLI. A reviewed import accepts a task body
without `## Implementation Notes`, because that section is optional there. `task author` then refuses
the task with `does not contain authorable section "Implementation Notes"`, writes nothing, and names
no step. The `taskrail-task-review` skill sends the user to this command. `start` followed by
`task release` adds the heading, and `task author` works after that.

Outcome: the reviewed body of an imported task can be replaced with `task author`.

## Acceptance

- `task author` works on a `todo` task without the section and keeps every other byte that it keeps today.

## Verification Notes

- Real CLI: import a reviewed decomposition with and without the section, then run `task author` on both tasks.

## Implementation Notes
