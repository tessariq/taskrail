---
id: T-497-report-evidence-violations-from-every-writer
title: Report evidence violations from every writer
status: todo
priority: low
spec_ref: specs/v0.5.0.md#canonical-transition-order
dependencies:
    - T-494-keep-state-valid-when-the-last-verified-task-is
updated_at: "2026-12-25T21:05:02Z"
---

# T-497-report-evidence-violations-from-every-writer Report evidence violations from every writer

## Description

Bug, reproduced on Linux with the real CLI while fixing T-494; older than that
task. When a verification report contradicts its task, `taskrail validate` exits 1,
but `start`, `task repoint`, `task release`, and the preview of `repair` still
return `"valid": true`. They use `validateInMemory`, which leaves out the
verification evidence. T-494 fixed this for `task rename` only.

It needs a report that was edited or damaged, or a repository that an older rename
left invalid. No work is lost and `validate` and `loop` still refuse correctly, but
the writer reports a false success.

Outcome: the validation that a writer reports equals the result of `validate`.

## Acceptance

- With a contradicting report, `start`, `complete`, `block`, `task repoint`, `task release`, `task dependency`, `task loop`, and `repair` report the same violations as `validate`.
- A lifecycle command that adds no violation still succeeds, also when it changes the text of one that already existed.
- `verify` can still replace a state summary that names a missing task.
- A preview and the matching write agree.

## Verification Notes

- Service test: contradict one report and compare the validation of each writer with `Validate`.
- Real CLI: complete a task whose earlier report is contradicting, before and after the fix.

## Implementation Notes
