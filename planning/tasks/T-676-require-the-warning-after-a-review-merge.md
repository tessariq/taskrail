---
id: T-676-require-the-warning-after-a-review-merge
title: Require the warning after a review merge
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:14:23Z"
---

# T-676-require-the-warning-after-a-review-merge Require the warning after a review merge

## Description

From the v0.5.0 spec review (ADV-204), reproduced there with the real CLI. After review delivery
merged the work remotely, the tasks stay `todo` in the local branch, and the next loop can run them
again. The program warns in `next_action`, and `docs/loop.md` explains it, but no spec requires it.

Outcome: the v0.6.0 spec requires the warning.

## Acceptance

- The spec says that a confirmed merge changes neither the local branch nor its tasks, and that `next_action` tells the operator to bring in the merge first.
- A test fails if the advice disappears.

## Verification Notes

- Run a batch with a scripted review adapter that merges, and read `next_action`.

## Implementation Notes
