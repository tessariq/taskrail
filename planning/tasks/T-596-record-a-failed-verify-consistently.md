---
id: T-596-record-a-failed-verify-consistently
title: Record a failed verify consistently
status: todo
priority: low
spec_ref: specs/v0.5.0.md#canonical-transition-order
dependencies: []
updated_at: "2026-12-28T13:41:35Z"
---

# T-596-record-a-failed-verify-consistently Record a failed verify consistently

## Description

Bug, found at a9bd66f by the acceptance check with the real CLI; the same in earlier
builds. With almost no free disk space, `verify --result pass` can exit 1 although the task
and `STATE.md` already record the pass, while its report is missing. `validate` calls the
state valid. Running the command again works.

It needs a full disk, and the command reports the failure, so no success is claimed.

Outcome: a failed `verify` records nothing, or says what it recorded.

## Acceptance

- After `verify` fails on a full disk, the task, `STATE.md`, and the report agree, or the error names what is recorded and the step that completes it.

## Verification Notes

- Real CLI on a small ext4 image with 0 to 20 KiB free.

## Implementation Notes
