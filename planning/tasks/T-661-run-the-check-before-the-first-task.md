---
id: T-661-run-the-check-before-the-first-task
title: Run the check before the first task
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2026-12-31T21:05:12Z"
---

# T-661-run-the-check-before-the-first-task Run the check before the first task

## Description

Idea from the v0.5.0 spec review (ADDS-102). A loop runs `--check` only after an agent delivered
work. If the check already fails on the starting commit, or cannot work in this environment, the
operator learns it after paying for one agent run or a whole parallel batch, and the result blames
the task.

Outcome: a loop finds out that its check fails before it starts the first agent.

## Acceptance

- The check runs once on the starting `HEAD` before the first child, under the same timeout and read-only rules. A failure refuses the run and says that no task ran.
- The design decides whether this is the default or needs a flag, and how a dry run reports it.

## Verification Notes

- Real CLI: a check that always fails, sequential and parallel, and one that passes.

## Implementation Notes
