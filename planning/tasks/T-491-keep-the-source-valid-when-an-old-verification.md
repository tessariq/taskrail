---
id: T-491-keep-the-source-valid-when-an-old-verification
title: Keep the source valid when an old verification report exists
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#canonical-transition-order
dependencies:
    - T-441-clarify-one-frontier-per-parallel-invocation
updated_at: "2026-12-25T08:01:52Z"
---

# T-491-keep-the-source-valid-when-an-old-verification Keep the source valid when an old verification report exists

## Description

Bug, reproduced on Linux with the real CLI at 41eed9c in the review of T-441;
older than that task. A parallel loop can end as `batch_pass` with exit 0 and
leave a source repository that `taskrail validate` calls invalid:
`missing latest verification report <id>`. The next loop then refuses to start,
and `next_action` says nothing about it.

To reproduce, complete and verify an allowed task on a side branch, commit, and
switch back. Its ignored report stays in `planning/artifacts/verify/<task>/`, while
the task is `todo` again without verification fields. Then run a parallel batch
that publishes the task. The new report exists only in the worker clone.

`validateVerificationEvidence` skips a task without a report directory, but treats
one old report as proof that the latest must be there too. The spec says that
absent producer-local reports do not make portable committed state invalid.

T-488 rejects a task that already carries a verification before it is published.
Fixing it probably makes a reworked task reach this bug too.

Outcome: a missing ignored report never makes published work invalid.

## Acceptance

- After the reproduction above, `taskrail validate` passes and the next loop can start.
- The batch reports `validation.valid: true` and names the remaining eligible task.
- A report that exists but contradicts the task or its predecessor chain is still a violation.
- `verify` and the loop's own postflight still require the fresh report in the workspace that produced it.

## Verification Notes

- Unit test for validation with an older report and a missing latest one, and one with a contradicting report.
- Run the reproduction with the real CLI before and after the fix.

## Implementation Notes
