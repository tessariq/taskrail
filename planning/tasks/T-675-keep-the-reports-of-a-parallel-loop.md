---
id: T-675-keep-the-reports-of-a-parallel-loop
title: Keep the reports of a parallel loop
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:14:22Z"
---

# T-675-keep-the-reports-of-a-parallel-loop Keep the reports of a parallel loop

## Description

Idea from the v0.5.0 spec review (ADDS-206). A parallel loop that succeeds deletes the clones of its
workers and with them the verification reports and manual-test evidence. A sequential loop keeps
both. The spec and `docs/loop.md` state the loss.

Outcome: the reports of a successful parallel loop stay available.

## Acceptance

- After a successful batch, the reports and the evidence of each published task are in the ignored artifacts directory of the source, and `validate` accepts them.
- Decide this together with T-469, which covers clones of accepted but unpublished tasks.

## Verification Notes

- Real CLI: two tasks in parallel with each value of `--keep-workspaces`, then list the artifacts directory and run `validate`.

## Implementation Notes
