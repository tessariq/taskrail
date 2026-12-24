---
id: T-462-isolate-parallel-candidates-from-leftover-git
title: Isolate parallel candidates from leftover Git state
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#parallel-isolated-clone-batches
dependencies:
    - T-427-validate-each-replayed-parallel-candidate
updated_at: "2026-12-24T00:29:56Z"
---

# T-462-isolate-parallel-candidates-from-leftover-git Isolate parallel candidates from leftover Git state

## Description

T-427 validates the exact tree of each parallel candidate before its integration
commit and rebuilds the clone's worktree after a failure. State inside the
clone's `.git` is still shared by every candidate in the batch. Review of T-427
reproduced these cases with a conflict child, both at 8c4031b and with T-427:

- `refs/replace` replaced `HEAD`, and an earlier accepted candidate's change
  disappeared from the published tree while its task was reported integrated.
- `.git/info/attributes` with `* merge=union` turned a later candidate's conflict
  into a silent merge.
- A commit hook changed the index after validation, so the commit differed from
  the validated tree.
- A `git fetch` by the child replaced `FETCH_HEAD`, so the integration commit got
  the wrong message and author metadata.

Outcome: nothing a candidate's child leaves in the integration clone's Git
directory can change what a later candidate commits, and every integration commit
has the tree Taskrail validated and the metadata of its frozen candidate.

A process that is still running is T-461, not this task.

## Acceptance

- The tree of each integration commit equals the validated tree; otherwise the candidate is `integration_failed` with a coded violation.
- Commit metadata comes from the frozen candidate commit, not from `FETCH_HEAD`.
- Hooks, replace refs, and `.git/info` files left by one candidate's child cannot affect a later candidate; if Taskrail cannot rule that out, the batch stops without publication and says why.
- Ordinary conflict resolutions and later independent candidates still integrate.

## Verification Notes

- Integration tests with a conflict child that leaves a replace ref, an attributes file, a commit hook, and a changed `FETCH_HEAD`.
- `TestLoopExecuteParallelConflictBoundary/missing-fetch-head` expects today's failure and needs a new expectation.

## Implementation Notes
