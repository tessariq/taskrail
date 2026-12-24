---
id: T-462-isolate-parallel-candidates-from-leftover-git
title: Isolate parallel candidates from leftover Git state
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#parallel-isolated-clone-batches
dependencies:
    - T-427-validate-each-replayed-parallel-candidate
updated_at: "2026-12-24T11:09:03Z"
completion_id: "970c23a81c3ef0561162c74e949949ad"
last_verification_id: "48dd42efc8651f39114c3c192d2a8de1"
last_verification_result: pass
last_verified_at: "2026-12-24T11:09:03Z"
last_verified_completion_id: "970c23a81c3ef0561162c74e949949ad"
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

- Taskrail does not look for leftover state. It recreates the integration clone from a sibling clone (`base`) in which only Git object transfer runs. From a conflict child only the staged tree crosses over.
- The previous clone is renamed before it is deleted and returns if the rebuild fails, because it can hold the only copy of accepted commits. Undeletable files, such as a Go module cache, no longer stop the batch.
- Commits still use `git commit -C`, so the caller's own hooks and signing apply. Tree, parent, author, committer, and message are compared afterwards.
- A failed rebuild is a new batch stop. The third acceptance criterion allows it; the spec does not name it.
- A changed Git configuration still stops the batch, although the rebuild would discard the change.
- The `git-state` conflict mode and the changed `FETCH_HEAD` case replace `missing-fetch-head`: nothing reads that file any more.
- The maintainer approved both spec additions. Independent findings became T-476 and T-477.
- 2026-12-24T11:09:02Z: Parallel loops recreate the integration clone from an untouched copy, and every integration commit is compared with its validated tree, parent, and frozen candidate metadata.
- 2026-12-24T11:09:03Z: verification pass id 48dd42efc8651f39114c3c192d2a8de1 previous none completion 970c23a81c3ef0561162c74e949949ad
