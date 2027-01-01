---
id: T-669-keep-parallel-workers-from-pushing-to-the-source
title: Keep parallel workers from pushing to the source
status: todo
priority: medium
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:14:16Z"
---

# T-669-keep-parallel-workers-from-pushing-to-the-source Keep parallel workers from pushing to the source

## Description

From the v0.5.0 spec review (ADV-202), reproduced with the real CLI. The clone of a parallel worker
has the source repository as its writable `origin`. If a worker runs
`git push origin HEAD:refs/heads/feature-1`, the branch lands in the source. The batch then ends as
`batch_failed` with `source_drift`, publishes nothing, and does not name the worker, which it
reports as passed. v0.5.0 documents this limit.

Outcome: one worker that pushes cannot stop the publication of the others.

## Acceptance

- A plain `git push` from a worker or integration clone does not change the source repository.
- If the source changes anyway, the report names the changed refs.
- Fetching what a worker needs at the start still works.

## Verification Notes

- Real CLI: two independent tasks, one worker pushes to `origin` with and without a branch name, and a control.

## Implementation Notes
