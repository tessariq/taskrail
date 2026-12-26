---
id: T-501-keep-comments-when-a-dependency-edit-rewrites-the
title: Keep comments when a dependency edit rewrites the list
status: todo
priority: low
spec_ref: specs/v0.5.0.md#canonical-transition-order
dependencies:
    - T-499-keep-unindented-dependency-lists-when-editing-them
updated_at: "2026-12-26T02:51:29Z"
---

# T-501-keep-comments-when-a-dependency-edit-rewrites-the Keep comments when a dependency edit rewrites the list

## Description

Bug, reproduced on Linux with the real CLI while fixing T-499; older than that
task. `task dependency remove` deletes one line only if the entry is written as a
plain `- <id>`. If the entry is quoted, has a comment on its line, or has more than
one space after the dash, the command rewrites the whole list and drops every comment
in it without a warning. For example, removing `T-002-b` here also deletes the
comment on the other entry:

    dependencies:
        # needed for the parser
        - T-001-a
        - "T-002-b"

The dependencies are correct and `validate` passes, so only a review of the diff shows
the loss. It needs a task written or formatted by hand, and Git keeps the old text.

Outcome: removing one entry of a list with one entry per line keeps the comments and
the format of the other entries.

## Acceptance

- `task dependency remove` of a quoted entry, or of one with a comment on its line, removes only that entry's line, in indented and unindented lists.
- Edits that keep the comments today keep their exact bytes.
- `docs/commands.md` describes which edits still rewrite the list.

## Verification Notes

- Extend the table test of T-499 with a quoted and a commented entry next to a commented one.
- Real CLI: the example above before and after the fix.

## Implementation Notes
