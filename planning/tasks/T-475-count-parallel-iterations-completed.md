---
id: T-475-count-parallel-iterations-completed
title: Count parallel workers in iterations_completed
status: completed
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-24T22:25:04Z"
completion_id: "c7065140dc9701970702e6268dd6846c"
last_verification_id: "de11ba7f2752a71b5467a70c11e44c4a"
last_verification_result: pass
last_verified_at: "2026-12-24T22:25:04Z"
last_verified_completion_id: "c7065140dc9701970702e6268dd6846c"
---

# T-475-count-parallel-iterations-completed Count parallel workers in iterations_completed

## Description

Bug, reproduced at f7a6713 by the loop safety QA. `iterations_completed` is 0 in
every parallel result, even for a `batch_pass` with two published tasks, because
only the sequential path updates it. The spec says the field counts children that
launched and reached termination and containment postflight
(specs/v0.5.0.md#cross-platform-autonomous-loop). Automation that reads it
concludes that nothing ran.

Outcome: the field counts a parallel batch's task attempts by the same rule as a
sequential run.

## Acceptance

- A parallel result counts each worker child that launched and reached postflight, whether or not its task was published.
- A worker that never launched is not counted.
- Sequential counts and the result-file format do not change.

## Verification Notes

- Cases for `batch_pass`, `batch_partial`, and a worker that cannot launch, with counts derived from the scenario; include them in the contract test in `loop_result_contract_test.go`.

## Implementation Notes

- 2026-12-24T22:25:03Z: A parallel batch now sums the per-child count that the sequential loop already used. Launched workers count whether or not their task was published; workers that never launched, conflict and aggregate children, checks, and review adapters do not. The worker functions moved unchanged to loop_parallel_worker.go because loop_parallel.go is over the size limit.
- 2026-12-24T22:25:04Z: verification pass id de11ba7f2752a71b5467a70c11e44c4a previous none completion c7065140dc9701970702e6268dd6846c
