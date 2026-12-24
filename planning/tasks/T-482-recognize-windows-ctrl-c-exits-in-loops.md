---
id: T-482-recognize-windows-ctrl-c-exits-in-loops
title: Recognize Windows Ctrl-C exits in loops
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-474-report-loop-interrupts-as-interrupts
updated_at: "2026-12-24T21:17:24Z"
---

# T-482-recognize-windows-ctrl-c-exits-in-loops Recognize Windows Ctrl-C exits in loops

## Description

On Windows, an interrupted loop can still blame the check or child. Children are
created without their own console process group, so Ctrl-C reaches them directly.
A program that does not handle it exits with `0xC000013A`
(`STATUS_CONTROL_C_EXIT`), and Windows containment reports no signal. If the
program exits before the loop acts on its own interrupt, `endedByJobSignal` does
not recognize it. The result is then `check_failed`, a rejected candidate, or a
`child_failed` that names no interrupt.

Found by source review in T-474, which fixed the same race on Unix. It predates
T-474 and was not reproduced on Windows.

Outcome: on Windows, a check or child that Ctrl-C ended counts as interrupted.

## Acceptance

- A Windows check or child that exits with `0xC000013A` while the loop is interrupted is reported as interrupted, and neither it nor the task is blamed.
- The same exit code without an interrupt stays the program's own failure.
- Timeouts and other nonzero exit codes keep their outcomes on Windows.

## Verification Notes

- Reproduce first on Windows with a console Ctrl-C event sent to a loop whose check does not handle it.
- Automated Windows case next to the Unix case `TestLoopRecognizesChildEndedByJobSignal`.

## Implementation Notes
