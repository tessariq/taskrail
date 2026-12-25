---
id: T-489-name-the-change-that-refuses-review-delivery
title: Name the change that refuses review delivery
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-470-explain-every-stopped-loop-in-the-result-file
updated_at: "2026-12-25T05:23:59Z"
---

# T-489-name-the-change-that-refuses-review-delivery Name the change that refuses review delivery

## Description

Found while reviewing T-470; older than that task. When the source no longer
matches the frozen preflight, `reviewPublicationBinding` refuses review delivery
without saying what changed. The report has only `adapter_failed`, although the
adapter did nothing wrong:

- A changed root ref such as `ORIG_HEAD`, or an ignored file, adds no
  `source_drift`, because `observeParallelSource` does not compare it. `git` looks
  clean, so nothing points to the cause.
- If the source changed before the capability probe, the adapter never runs and
  `delivery.capability` is null. `next_action` still says that the probe failed and
  asks to inspect its receipt.

## Acceptance

- A review delivery refused because the source, the integration repository, or the check executable changed names the part that changed.
- `next_action` mentions the capability probe and its receipt only if the adapter ran.
- A refusal by the adapter itself keeps its message and advice.

## Verification Notes

- Refuse a review preflight with a stray file before the probe, and a delivery with an `ORIG_HEAD` written between two operations; check the violations and `next_action`.

## Implementation Notes
