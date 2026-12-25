---
id: T-441-clarify-one-frontier-per-parallel-invocation
title: Clarify one frontier per parallel loop invocation
status: completed
priority: low
spec_ref: specs/v0.5.0.md#parallel-isolated-clone-batches
dependencies: []
updated_at: "2026-12-25T08:01:39Z"
completion_id: "c0f26ba03cd236d821747da527901558"
last_verification_id: "d080eb8fa33ffc35a55b3681d335a32a"
last_verification_result: pass
last_verified_at: "2026-12-25T08:01:39Z"
last_verified_completion_id: "c0f26ba03cd236d821747da527901558"
---

# T-441-clarify-one-frontier-per-parallel-invocation Clarify one frontier per parallel loop invocation

## Description

The spec now states that one parallel invocation runs exactly one frontier:
`--max-iterations` greater than `--parallel` is `invalid_arguments`, and
remaining eligible work is reported, never launched. Today
`loopParallelExecute` runs one frontier while silently ignoring a larger
`--max-iterations`, and the result reports no remaining work. Found in the
2026-10-31 critical review of the loop family at 5672a13.

## Acceptance

- Parallel dry-run and execution with `--max-iterations` greater than `--parallel` return `invalid_arguments` before any workspace is created.
- A batch that leaves eligible allowed work reports it as remaining work in the parallel diagnostic.
- docs/loop.md describes the one-frontier rule.

## Verification Notes

- Smoke tests for the refusal; integration test with three eligible tasks and width two asserting the remaining task.

## Implementation Notes

- 2026-12-25T08:01:38Z: A parallel loop refuses --max-iterations above --parallel with invalid_arguments before any workspace exists, and remaining_task names the next eligible task outside the frontier, read from the source after delivery. After a review merge, next_action says to bring the merge into the local branch first.
- 2026-12-25T08:01:39Z: verification pass id d080eb8fa33ffc35a55b3681d335a32a previous none completion c0f26ba03cd236d821747da527901558
