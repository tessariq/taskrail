---
id: T-658-refuse-a-loop-without-a-plan
title: Refuse a loop without a plan
status: todo
priority: medium
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2026-12-31T21:05:08Z"
---

# T-658-refuse-a-loop-without-a-plan Refuse a loop without a plan

## Description

From the v0.5.0 spec review (ADV-102), reproduced with the real CLI. In a Git repository without a
plan, for example on a branch from before Taskrail was added, `taskrail loop` creates an empty local
plan, finds no task, and exits 0 with `no_work`. Such a run can never do work, so automation reports
success although nothing ran. After a switch to the branch with the plan, commands refuse until the
operator sets the empty plan aside. v0.5.0 documents this.

Outcome: a loop without a plan refuses and writes nothing.

## Acceptance

- `loop` refuses with `not_initialized` before any write, as its dry run does.
- The other commands that start a local plan implicitly keep doing so.

## Verification Notes

- Real CLI: run a loop on a branch without the plan, switch to the branch with it, and run `status`.

## Implementation Notes
