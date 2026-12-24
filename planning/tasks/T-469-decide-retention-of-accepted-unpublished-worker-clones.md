---
id: T-469-decide-retention-of-accepted-unpublished-worker-clones
title: Decide retention of accepted but unpublished worker clones
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#parallel-isolated-clone-batches
dependencies:
    - T-461-stop-parallel-batches-after-surviving-children
updated_at: "2026-12-24T05:32:22Z"
---

# T-469-decide-retention-of-accepted-unpublished-worker-clones Decide retention of accepted but unpublished worker clones

## Description

When a local parallel batch stops or its aggregate gate fails, the default
`--keep-workspaces failure` deletes the clone of every worker that was already
integrated, although its task is still unpublished. Its commit survives in the
retained integration clone, but its ignored files, such as verification reports,
are lost. After a T-461 stop, the only remaining copy sits in the clone that a
surviving process may still write to. Review delivery keeps these worker clones.

The spec says `failure` "retains only failed worker or integration workspaces",
which arguably requires the deletion. Changing it needs maintainer approval.

Outcome: a recorded decision on whether `failure` keeps accepted but unpublished
worker clones in local delivery, with spec, code, and docs in agreement.

## Acceptance

- A maintainer decides, and the spec states the rule for accepted but unpublished workers in both delivery modes.
- Local delivery follows that rule after a batch stop, an aggregate failure, and a refused publication.
- `never` still removes every workspace and `always` still keeps every workspace.

## Verification Notes

- `LoopExecute` test with local delivery and `failure`: the first worker integrates, a later check stops the batch, and the first worker's clone matches the decision.
- The condition is `unpublished` in `cleanupParallelWorkspaces` (internal/taskrail/loop_parallel.go).

## Implementation Notes
