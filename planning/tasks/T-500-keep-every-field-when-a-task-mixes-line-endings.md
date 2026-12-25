---
id: T-500-keep-every-field-when-a-task-mixes-line-endings
title: Keep every field when a task mixes line endings
status: todo
priority: low
spec_ref: specs/v0.5.0.md#canonical-transition-order
dependencies:
    - T-494-keep-state-valid-when-the-last-verified-task-is
updated_at: "2026-12-25T21:05:03Z"
---

# T-500-keep-every-field-when-a-task-mixes-line-endings Keep every field when a task mixes line endings

## Description

Bug, reproduced on Linux with the real CLI while fixing T-494; older than that
task. If a CRLF task file has one line that ends in LF, `replaceTaskField` treats it
and the next line as one. When that line is `updated_at`, a command replaces both.
A custom field on the next line, such as `x_owner: anna`, disappears, while
`start`, `task repoint`, and `task loop allow` exit 0 and `validate` passes.
`task rename` loses such a field too, but since T-494 it refuses if a field that
Taskrail knows would change.

It needs a file with mixed line endings, for example after a merge or an edit on
two systems, and a field that Taskrail does not know. That field is lost silently.

Outcome: a writer changes only the fields it owns, whatever the line endings.

## Acceptance

- In a CRLF file with an LF line, and an LF file with a CR line, `start`, `complete`, `verify`, `task repoint`, `task loop allow`, and `task rename` keep every other field, or refuse and write nothing.
- Files with one kind of line ending keep their bytes as before.

## Verification Notes

- Unit test of the field patch with mixed line endings, and one service test for a lifecycle writer.
- Real CLI: `start` on a CRLF file with one LF line and a custom field, before and after the fix.

## Implementation Notes
