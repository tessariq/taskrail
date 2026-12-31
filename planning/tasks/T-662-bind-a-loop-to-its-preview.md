---
id: T-662-bind-a-loop-to-its-preview
title: Bind a loop to its preview
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2026-12-31T21:05:14Z"
---

# T-662-bind-a-loop-to-its-preview Bind a loop to its preview

## Description

Idea from the v0.5.0 spec review (ADDS-103), reproduced with the real CLI. A loop selects its tasks
again when it starts. If somebody adds or changes a task after the preview, the loop runs another
task than the one that the operator confirmed. Held tasks still never run.

Outcome: an operator can bind a loop to the preview that they confirmed.

## Acceptance

- Optional operands from the dry run, such as the starting `HEAD` and the selected tasks, make the loop refuse before any child if they no longer match.
- The `taskrail-loop` skill passes them after the operator confirmed the plan.

## Verification Notes

- Real CLI: preview, commit another allowed task with a higher priority, then start the loop with and without the operands.

## Implementation Notes
