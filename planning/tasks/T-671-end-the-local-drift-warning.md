---
id: T-671-end-the-local-drift-warning
title: End the local drift warning
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:14:18Z"
---

# T-671-end-the-local-drift-warning End the local drift warning

## Description

From the v0.5.0 spec review (GAPS-203), reproduced there with the real CLI. After an amend, a rebase,
or a squash merge, the commit that a local plan recorded at its start is gone from the history. Every
command then prints the `local_head_drift` warning, and only a promotion ends it.

Outcome: a user who has checked the plan can end the warning.

## Acceptance

- An explicit step renews the recorded commit, and the warning names it.
- No ordinary command renews it silently.

## Verification Notes

- Real CLI: amend the recorded commit, run `status`, take the step, and run `status` again.

## Implementation Notes
