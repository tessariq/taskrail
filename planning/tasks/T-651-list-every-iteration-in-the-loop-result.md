---
id: T-651-list-every-iteration-in-the-loop-result
title: List every iteration in the loop result
status: todo
priority: medium
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2026-12-31T19:46:35Z"
---

# T-651-list-every-iteration-in-the-loop-result List every iteration in the loop result

## Description

From the v0.5.0 spec review (GAPS-002), reproduced with the real CLI. The result file of a sequential
loop with several tasks describes only the last one. Earlier tasks, commits, and check evidence are
missing. v0.5.0 documents this limit.

Outcome: the result file accounts for every task that the loop ran.

## Acceptance

- The result lists every completed iteration in order, with its task, outcome, commits, and check evidence.
- The changed shape follows the envelope version rule.

## Verification Notes

- Real CLI: a loop with three tasks and a check, once with success and once with a failure in the last task.

## Implementation Notes
