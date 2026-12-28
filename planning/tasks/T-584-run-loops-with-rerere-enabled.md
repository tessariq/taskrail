---
id: T-584-run-loops-with-rerere-enabled
title: Run loops with rerere enabled
status: todo
priority: high
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-28T04:04:04Z"
---

# T-584-run-loops-with-rerere-enabled Run loops with rerere enabled

## Description

Bug, reproduced at 1335f4f with the real CLI. With `rerere.enabled=true` in the user's global
Git configuration, an ordinary `git commit` creates an empty `MERGE_RR` in the Git directory.
The loop takes it for a new root ref:

- Every parallel loop ends as `batch_failed`, because each worker clone is new. The finished
  work is not delivered.
- The first sequential loop in a repository ends as `invalid_postflight` after its commit.

The setting is common, and no document mentions the problem. Without it, all loops pass. No work
is lost, but parallel loops are unusable for these users.

The spec excludes only `COMMIT_EDITMSG` from the compared names. `MERGE_RR` is a list of
conflicted paths and never a ref, so the exclusion can cover it in the same way.

Outcome: a loop works the same with and without rerere.

## Acceptance

- With `rerere.enabled=true`, sequential and parallel loops with local and review delivery pass as they do without it, also when a replay conflict occurs.
- Every other new or changed root ref candidate is still refused.
- Both places in `specs/v0.5.0.md` that name the exclusion name `MERGE_RR` too, and `docs/loop.md` agrees.

## Verification Notes

- Real CLI with a global `rerere.enabled` of true and false. Repeat a parallel run with a conflict, so that rerere records and replays a resolution.

## Implementation Notes
