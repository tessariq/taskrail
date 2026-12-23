---
id: T-461-stop-parallel-batches-after-surviving-children
title: Stop parallel batches after surviving loop children
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-431-bound-loop-child-timeout-when-descendant-holds-output
updated_at: "2026-12-23T21:27:18Z"
---

# T-461-stop-parallel-batches-after-surviving-children Stop parallel batches after surviving loop children

## Description

T-431 stops a parallel batch when a conflict child or candidate check still holds
its pipes after the grace, because the escaped process may keep writing to the
shared integration clone. The same hazard exists when containment itself fails:
a conflict child or candidate check that ends with `Survivors` or a
`ContainmentError` closes the pipes at once, so `PipesAbandoned` normally stays
false. Only that candidate fails, and the batch continues in the same clone. This
was found by source review in T-431 and behaves the same at b078ea6; it has not
been reproduced.

Outcome: no parallel batch integrates or publishes from an integration clone that
a known surviving process may still be writing to.

The spec says a conflict child's failure does not prevent later candidates from
being considered, without an exception for a process that may still be running.
Adding that exception to `specs/v0.5.0.md` needs maintainer approval.

## Acceptance

- After a conflict child or candidate check ends with known survivors or a containment error, no later candidate and no aggregate child runs, and nothing is published.
- The report names the reason in the batch violations as well as on the worker.
- An ordinary contained failure still lets later independent candidates proceed.
- The spec states when a batch stops for a process that may still be running, once a maintainer approves the wording.

## Verification Notes

- Extend `TestParallelIntegrationStopsAfterAbandonedProcess` with a survivor case that uses the existing `unixKill` and `unixProcessGroupIsAlive` test hooks.
- Keep `TestLoopExecuteParallelConflictBoundary` passing for the contained failures.

## Implementation Notes
