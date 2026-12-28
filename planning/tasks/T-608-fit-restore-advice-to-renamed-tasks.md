---
id: T-608-fit-restore-advice-to-renamed-tasks
title: Fit the restore advice to renamed tasks
status: todo
priority: low
spec_ref: specs/v0.5.0.md#layout-compatibility-and-upgrade
dependencies: []
updated_at: "2026-12-28T20:48:27Z"
---

# T-608-fit-restore-advice-to-renamed-tasks Fit the restore advice to renamed tasks

## Description

Found at 885b43a by the acceptance check with the real CLI. When the layout 2 upgrade finds
files that only Git still has, its advice does not fit three cases:

- After a v0.4.0 `task rename` that was not committed, it first prints a `git checkout` that brings the old file back beside the new one. The next run then refuses because two tasks share a number. The other printed advice, to commit first, works.
- For a file known only through `git add -N`, the command creates an empty task file, and the next run fails.
- The message about a linked plan file prints control characters from a file name unescaped.

No work is lost.

Outcome: the first printed step works in these cases too.

## Acceptance

- If the missing task's number exists in another task file, the message advises to commit the rename.
- A file without content in Git gets no restore command.
- File names in the message are quoted.

## Verification Notes

- Real CLI: rename with v0.4.0 and upgrade before a commit; `git add -N`, delete, upgrade.

## Implementation Notes
