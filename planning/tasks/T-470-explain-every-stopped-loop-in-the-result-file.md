---
id: T-470-explain-every-stopped-loop-in-the-result-file
title: Explain every stopped loop in the result file
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-432-make-loop-result-file-diagnostics-match-schema
updated_at: "2026-12-25T05:48:41Z"
completion_id: "d7ec60453119e6aa9870dce00c0c364b"
last_verification_id: "e111cff227ee65998731808954225cb6"
last_verification_result: pass
last_verified_at: "2026-12-25T05:48:41Z"
last_verified_completion_id: "d7ec60453119e6aa9870dce00c0c364b"
---

# T-470-explain-every-stopped-loop-in-the-result-file Explain every stopped loop in the result file

## Description

A loop result file should say why the loop stopped and show the repository as it
was observed. These paths, all older than T-432 and found in its review, match
the schema but break that:

- `loopExecuteAdvance` (failed selection or snapshot) and the recovery override
  in `cmd/taskrail/loop.go` report `invalid_postflight` with no violation.
- A sequential child interrupted after it exits zero is `child_failed` with no
  reason.
- `finishParallelDelivery` and a review-preflight refusal return without
  observing the source again, so `git.clean` can be true beside
  `validation.valid: false`.
- `parallelSourceObservation` and `loopParallelFinishReview` report a read error
  as `source_drift`.
- A cleanup failure turns a batch that published nothing into `batch_partial`.

## Acceptance

- Every result file whose outcome is a failure carries at least one violation, a
  nonzero exit code, a signal, or a timeout that explains it.
- After a parallel batch, `git` describes the source as last observed; a changed
  source adds `source_drift`, and a failed read says that it failed.
- A batch with no published task is never `batch_partial`.

## Verification Notes

- One case per path above, checked with the contract checker in
  `loop_result_contract_test.go`; an ordinary nonzero exit gains no violation.

## Implementation Notes

- 2026-12-25T05:48:41Z: Every failed loop now names a violation, nonzero exit, signal, or timeout, and a parallel batch that publishes nothing reports the source as last observed. Follow-ups: T-488, T-489.
- 2026-12-25T05:48:41Z: verification pass id e111cff227ee65998731808954225cb6 previous none completion d7ec60453119e6aa9870dce00c0c364b
