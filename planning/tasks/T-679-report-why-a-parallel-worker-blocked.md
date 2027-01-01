---
id: T-679-report-why-a-parallel-worker-blocked
title: Report why a parallel worker blocked its task
status: todo
priority: medium
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:42:55Z"
---

# T-679-report-why-a-parallel-worker-blocked Report why a parallel worker blocked its task

## Description

From the v0.5.0 spec review (GAPS-302), reproduced with the real CLI. If a worker of a parallel loop
blocks its task, the source keeps the task as `todo`. The block reason, the failed verification, and the
follow-up tasks are only in the clone of the worker, and with `--keep-workspaces never` they are lost.
The result does not contain the reason, and the next loop selects the task again. `docs/loop.md`
explains this.

Outcome: the operator learns why a parallel worker could not proceed.

## Acceptance

- The report and the result file contain the block reason, with every value of `--keep-workspaces`.
- `next_action` names the blocked task and how to keep the next loop from running it again.
- The design decides whether the block and its follow-ups reach the source repository.

## Verification Notes

- Real CLI: two tasks in parallel, one worker blocks its task with a reason and a follow-up, then a loop preview.

## Implementation Notes
