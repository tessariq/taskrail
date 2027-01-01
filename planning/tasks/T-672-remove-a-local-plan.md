---
id: T-672-remove-a-local-plan
title: Remove a local plan
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:14:19Z"
---

# T-672-remove-a-local-plan Remove a local plan

## Description

From the v0.5.0 spec review (ADDS-205, GAPS-204), reproduced with the real CLI. Taskrail has no step
to give up a local plan, although `next` can start one by itself. After `.taskrail/` was deleted, 16
skills in each assistant directory and the block in Git's exclude file stay, `next` starts a new
empty plan, and `init` refuses until the block is removed. The refusal of `init` names that step.

Outcome: a user can remove a local plan completely.

## Acceptance

- One command with a preview removes the plan, its skills that were not edited, and the block, unless another worktree needs it. It names what it keeps.
- Afterwards, `init` and `init --local` work as in a new repository.

## Verification Notes

- Real CLI: remove a plan with and without skills, with an edited skill, and beside a second worktree with a local plan.

## Implementation Notes
