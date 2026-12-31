---
id: T-657-remove-parallel-clones-with-read-only-directories
title: Remove parallel clones with read-only directories
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-647-accept-manual-test-evidence-in-a-loop
updated_at: "2026-12-31T20:16:14Z"
---

# T-657-remove-parallel-clones-with-read-only-directories Remove parallel clones with read-only directories

## Description

Found by the review of T-647 with the real CLI. If a parallel worker leaves an ignored directory
without write permission, such as a Go module cache, the batch publishes all tasks but ends as
`batch_partial` with `cleanup_failed` and exit code 1, and the clones stay. An ignored product
directory triggers this at 5c7e48d3 too. Since T-647, manual-test evidence can also contain one.
Until then, make the directories writable and delete the clones by hand.

Outcome: a read-only directory in a clone does not turn a published batch into a partial one.

## Acceptance

- A parallel loop whose worker leaves a read-only directory ends as `batch_pass`, and its clones are gone.
- Cleanup changes no permission outside the clones, also if a clone contains a symbolic link.

## Verification Notes

- Real CLI as an ordinary user: a worker that leaves a directory with mode 555 and a file in it, with a writable directory as the control, and a symbolic link to a directory outside the clone.

## Implementation Notes
