---
id: T-492-keep-note-text-from-breaking-the-task-file
title: Keep note text from breaking the task file
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-488-accept-a-second-verification-by-the-same-loop-child
updated_at: "2026-12-25T16:18:44Z"
completion_id: "1b9cc4a0bd7eb70399224ad6df1faa59"
last_verification_id: "c2199b2cd8813e061c8cffdf44e6cafe"
last_verification_result: pass
last_verified_at: "2026-12-25T16:18:44Z"
last_verified_completion_id: "1b9cc4a0bd7eb70399224ad6df1faa59"
---

# T-492-keep-note-text-from-breaking-the-task-file Keep note text from breaking the task file

## Description

Bug, reproduced on Linux with the real CLI while reviewing T-488; older than that
task. `complete --note` and the `--reason` flags write their text into the task
body as it is, and later checks read that body line by line. Some ordinary text
therefore changes what the file means:

- A note with a level 1 or 2 heading, such as `## Result`, or with a carriage
  return makes the loop reject finished work with `selected_task_mutation`. The
  loop cannot tell the heading from a changed task contract, so the fix belongs
  in the writer, not in that check.
- A completion note that repeats an exact verification line, or an unclosed code
  fence in an earlier reason, can make `validate` fail right after `complete`:
  `state verification tuple must match the latest unbound task note`.
- A completion note that quotes another task's verification line after a failed
  verification makes the loop reject the report of that failure.

Outcome: no accepted note or reason text can change how Taskrail reads the task
file.

## Acceptance

- After `start` and `complete` with each text above, `taskrail validate` passes.
- A loop child that completes and passes its task with each text is delivered as `completed_pass`.
- Every flag that writes note or reason text follows the same rule, and the text stays readable in the task file.
- A heading or contract section that a child adds by editing the file is still `selected_task_mutation`.

## Verification Notes

- Table test over the texts and the commands that write them, plus one loop integrity case per text.
- Run a one-task loop with the real CLI whose child completes with a `## Result` note, before and after the fix.

## Implementation Notes

- 2026-12-25T16:18:43Z: Notes, reasons, and follow-up descriptions of more than one line are written as a quote, and so is a single line that alone would read as a verification record. No accepted text changes how the task file or STATE.md is read. 31 note texts and 32 follow-up texts pass with the real CLI, including real loops; 21 and 11 failed before.
- 2026-12-25T16:18:44Z: verification pass id c2199b2cd8813e061c8cffdf44e6cafe previous none completion 1b9cc4a0bd7eb70399224ad6df1faa59
