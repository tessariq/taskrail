---
id: T-648-handle-a-missing-temporary-directory-in-a-loop
title: Handle a missing temporary directory in a loop
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-31T19:03:52Z"
---

# T-648-handle-a-missing-temporary-directory-in-a-loop Handle a missing temporary directory in a loop

## Description

Found by the acceptance check at 617cfb64 with the real CLI; T-615 introduced it. If `TMPDIR` names a
directory that does not exist, a sequential loop runs the child and then ends in `invalid_postflight`
with `postflight_evidence_missing` and `apply the earlier ignore rules: stat ...`. The same run passed
at 969244d. The commit stays, and a valid `TMPDIR` avoids the problem.

Outcome: a missing temporary directory does not turn finished work into a failed loop.

## Acceptance

- The loop either passes, or refuses before it starts the child and names the directory.

## Verification Notes

- Real CLI: a sequential loop with a missing `TMPDIR` in both storages, with a valid one as the control.

## Implementation Notes
