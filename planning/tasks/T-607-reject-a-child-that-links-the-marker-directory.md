---
id: T-607-reject-a-child-that-links-the-marker-directory
title: Reject a child that links the marker directory
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-28T20:48:26Z"
---

# T-607-reject-a-child-that-links-the-marker-directory Reject a child that links the marker directory

## Description

Bug, found at 885b43a by the acceptance check with the real CLI; the same at a9bd66f. If the
child of a sequential loop moves `.taskrail` to another directory of the repository, puts a
link in its place, and commits, the loop reports `completed_pass` and exits 0. Afterwards
`validate`, `status` and the next loop refuse and name the link and the step.
`specs/v0.5.0.md` requires `invalid_postflight` there. Parallel and review loops reject it.

An agent has no reason to do this, no work is lost, and the printed step repairs it.

Outcome: a sequential loop reports `invalid_postflight` if its child leaves a project that `validate` refuses.

## Acceptance

- A child that turns `.taskrail` into a link inside the repository ends in `invalid_postflight`, and the reason names it.

## Verification Notes

- Real CLI with a scripted child, and the same child in a parallel loop as the control.

## Implementation Notes
