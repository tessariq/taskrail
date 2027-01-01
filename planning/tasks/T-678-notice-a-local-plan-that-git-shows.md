---
id: T-678-notice-a-local-plan-that-git-shows
title: Notice a local plan that Git does not ignore
status: todo
priority: medium
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:42:54Z"
---

# T-678-notice-a-local-plan-that-git-shows Notice a local plan that Git does not ignore

## Description

From the v0.5.0 spec review (ADDS-301), reproduced with the real CLI. If a saved `.taskrail/` is copied
whole into another clone, nothing hides it from Git there. `validate` and `task new` work without a
warning, and `git add -A` stages the private plan. `docs/commands.md` gives safe steps.

Outcome: Taskrail never works silently on a local plan that Git does not ignore.

## Acceptance

- Commands that change a local plan refuse or warn while Git does not ignore it, and name a step that works.
- The documented restore works, also with replacement prompts.

## Verification Notes

- Real CLI: copy a local plan whole into a new clone, run `validate`, `task new`, and the named step, then `git add -A`.

## Implementation Notes
