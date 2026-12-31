---
id: T-659-name-the-way-out-of-a-reversed-follow-up
title: Name the way out of a reversed follow-up
status: todo
priority: medium
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2026-12-31T21:05:10Z"
---

# T-659-name-the-way-out-of-a-reversed-follow-up Name the way out of a reversed follow-up

## Description

From the v0.5.0 spec review (GAPS-101), reproduced with the real CLI. A follow-up from
`verify --create-followup` depends on the verified task. If that task is blocked and needs the
follow-up first, the two wait for each other, and `next` reports only `no eligible task`. v0.5.0
documents the two commands that turn the dependency around.

Outcome: Taskrail names the way out where the operator meets the problem.

## Acceptance

- When an open follow-up waits for the blocked task that created it, `next` or `status` names both tasks and the two dependency commands in the order that works.
- The follow-up keeps its dependency on the verified task by default.

## Verification Notes

- Real CLI: block a task, verify it as failed with a follow-up, then follow the printed steps until both tasks are done.

## Implementation Notes
