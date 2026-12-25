---
id: T-494-keep-state-valid-when-the-last-verified-task-is
title: Keep state valid when the last verified task is renamed
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#canonical-transition-order
dependencies:
    - T-491-keep-the-source-valid-when-an-old-verification
updated_at: "2026-12-25T21:12:25Z"
completion_id: "15a107fc6af30cbb5da935e1c8e43ed7"
last_verification_id: "d4c15cab4dd1e436e244bb7f8fb7b727"
last_verification_result: pass
last_verified_at: "2026-12-25T21:12:25Z"
last_verified_completion_id: "15a107fc6af30cbb5da935e1c8e43ed7"
---

# T-494-keep-state-valid-when-the-last-verified-task-is Keep state valid when the last verified task is renamed

## Description

Bug, reproduced on Linux with the real CLI while reviewing T-491; older than that
task. Renaming the task that `STATE.md` records as last verified prints
`validation: valid`, but the next `taskrail validate` fails with
`state verification tuple must match the task latest verification tuple`. The
state summary still names the old ID, so loops refuse to start until another
verification replaces it.

T-454 and T-459 cover other state fields that a rename leaves on the old ID.

Outcome: renaming the last verified task keeps the repository valid.

## Acceptance

- After `complete`, `verify --result pass`, and `task rename` of one task, `taskrail validate` passes and a loop can start.
- The state summary names the new ID and keeps its result, time, and verification ID.
- The same holds when `complete` cleared the task's verification after the last repository verification.
- A rename of any other task leaves the state summary unchanged.
- `task rename` and its dry run never report a repository as valid that `validate` rejects.

## Verification Notes

- Failing-first test that verifies, renames, and validates through the public service methods.
- Run the sequence with the real CLI before and after the fix.

## Implementation Notes

- 2026-12-25T21:12:24Z: task rename now moves the last verification summary to the new ID, and the rename and its dry run use every rule of validate, including the verification evidence. Reports stay under the old ID. Review found a second false valid: dependencies in unindented, quoted, commented, or multi-line lists were skipped; they are now rewritten, and the bytes to publish must load as the previewed task. Follow-ups: T-497, T-498, T-499, T-500.
- 2026-12-25T21:12:25Z: verification pass id d4c15cab4dd1e436e244bb7f8fb7b727 previous none completion 15a107fc6af30cbb5da935e1c8e43ed7
