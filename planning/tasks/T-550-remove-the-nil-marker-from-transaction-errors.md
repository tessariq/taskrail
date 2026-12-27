---
id: T-550-remove-the-nil-marker-from-transaction-errors
title: Remove the nil marker from transaction errors
status: todo
priority: low
spec_ref: specs/v0.5.0.md#uniform-agent-machine-results
dependencies: []
updated_at: "2026-12-27T06:10:18Z"
---

# T-550-remove-the-nil-marker-from-transaction-errors Remove the nil marker from transaction errors

## Description

Bug, reproduced on Linux with the real CLI while working on T-545. Some errors of a durable
transaction end with `%!w(<nil>)`, for example `durable transaction conflict at validating:
transaction set changed after validation: %!w(<nil>)`. The checks in
`internal/durabletx` wrap an error with `%w` also when they found a changed file and there is
no error.

This is rare in normal use: another process has to change a file of the transaction while it
runs. It loses no work, does not block the project, and reports no false success. The text
looks like a defect of Taskrail and often does not name the file.

Outcome: these errors read as a complete sentence, with the cause only when there is one.

## Acceptance

- No error of a durable transaction or recovery contains `%!w`.
- An error with a cause still wraps it, and codes, snapshots, and exit codes stay the same.

## Verification Notes

- Extend an existing conflict test in `internal/durabletx`: change a member between publication and the final check, and compare the text.

## Implementation Notes
