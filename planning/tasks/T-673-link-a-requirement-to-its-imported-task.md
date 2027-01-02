---
id: T-673-link-a-requirement-to-its-imported-task
title: Link a requirement to its imported task
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:14:20Z"
---

# T-673-link-a-requirement-to-its-imported-task Link a requirement to its imported task

## Description

Idea from the v0.5.0 spec review (ADDS-203). The trace of a published decomposition names only the
keys of the draft. After the import, no file says which task came from which key, so nobody can
follow a requirement to its task.

The task bodies have the same gap. In the real-agent session of the v0.5.0 release gate, the imported
tasks named each other by draft key, such as `member-sign-in`, because the import keeps reviewed bodies
exactly and the task IDs do not exist before it. The `dependencies` field had the right IDs.

Outcome: a requirement in a published trace leads to the imported task.

## Acceptance

- The import records the key and the ID of each task. T-520 needs a record of the import too, so decide both together.
- A reader of an imported task can find the task behind a draft key that the body names. The reviewed body stays exact.
- A later `task rename` does not break the link.

## Verification Notes

- Real CLI: import a decomposition, rename one task, and follow each requirement to its task.

## Implementation Notes
