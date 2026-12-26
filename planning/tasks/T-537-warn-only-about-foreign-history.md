---
id: T-537-warn-only-about-foreign-history
title: Warn about local drift only when the history differs
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies:
    - T-507-warn-about-local-head-drift
updated_at: "2026-12-26T17:45:50Z"
---

# T-537-warn-only-about-foreign-history Warn about local drift only when the history differs

## Description

Since T-507, every command in local mode warns with `local_head_drift` after the first
ordinary commit, for the life of the plan, because the origin record is never renewed.
A warning that is always there gets ignored, also when the plan really belongs to other
source history.

Decision for v0.5.0: warn only when the current history does not contain the commit the
plan was made at. New commits, and a branch that contains that commit, do not warn.
`local status` keeps reporting every kind of drift.

Outcome: the warning appears only when the local plan may describe other source history.

## Acceptance

- After ordinary commits, and on another branch or a detached `HEAD` that contains the origin commit, no command warns.
- When the current history does not contain the origin commit, or `HEAD` has no commit although the origin had one, each command warns as today.
- A plan made before the first commit never warns.
- When Git cannot answer the question, for example because the origin commit is missing from the clone, no command fails; the missing commit itself counts as not contained.
- The result of `local status` is unchanged, and committed storage still makes no Git call.

## Verification Notes

- Extend `TestLocalHeadDriftFollowsLocalStatus`: a new commit, a new branch, an older branch, an amended origin commit, unrelated history, an unborn `HEAD`, and a shallow clone.

## Implementation Notes
