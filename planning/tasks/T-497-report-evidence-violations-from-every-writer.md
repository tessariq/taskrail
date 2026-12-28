---
id: T-497-report-evidence-violations-from-every-writer
title: Report evidence violations from every writer
status: completed
priority: low
spec_ref: specs/v0.5.0.md#canonical-transition-order
dependencies:
    - T-494-keep-state-valid-when-the-last-verified-task-is
updated_at: "2026-12-28T02:17:05Z"
completion_id: "321ef0724733a26f45be4a7d25ba307e"
last_verification_id: "ba1924b9d07be0fab7fd07630c5fcfbb"
last_verification_result: pass
last_verified_at: "2026-12-28T02:17:05Z"
last_verified_completion_id: "321ef0724733a26f45be4a7d25ba307e"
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

- 2026-12-28T02:17:05Z: Delivered by T-556 and T-494. No further code change.
- 2026-12-28T02:17:05Z: verification pass id ba1924b9d07be0fab7fd07630c5fcfbb previous none completion 321ef0724733a26f45be4a7d25ba307e
