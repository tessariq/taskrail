---
id: T-549-report-a-finished-change-when-its-output-fails
title: Report a finished change when its output fails
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#uniform-agent-machine-results
dependencies: []
updated_at: "2026-12-27T06:10:18Z"
---

# T-549-report-a-finished-change-when-its-output-fails Report a finished change when its output fails

## Description

Bug, reproduced on Linux with the real CLI while working on T-545. When stdout cannot be
written, for example on a full disk, a command that already changed the plan reports only the
write error. `taskrail start <id> --json >/dev/full` exits 1 with
`write /dev/stdout: no space left on device`, but the task is `in_progress`. Text output does
the same. `finishCommand` in `cmd/taskrail/machine.go` returns the write error alone. For a
report that fails on its findings, such as `validate --json` on an invalid plan, it also drops
the reason `state invalid`.

This can happen in normal use, when output goes to a full disk. It loses no work and does not
block the project. It reports a false failure: a caller can take the change as not made and
repeat the command, which then refuses.

Outcome: an error about failed output says whether the command had finished, and keeps the
reason of a failed report.

## Acceptance

- A writer whose result cannot be written exits 1, and its error names the write failure and says that the command itself finished.
- A read-only report or a preview does not claim a change.
- `validate` on an invalid plan names both the write failure and `state invalid`.
- Text and JSON mode behave the same.

## Verification Notes

- Real CLI on Linux: run `start`, `status`, and `validate` with stdout on `/dev/full`, with and without `--json`. A test can use a writer that fails.

## Implementation Notes
