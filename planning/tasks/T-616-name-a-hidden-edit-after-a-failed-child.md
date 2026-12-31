---
id: T-616-name-a-hidden-edit-after-a-failed-child
title: Name a hidden edit after a failed child
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-28T23:33:00Z"
---

# T-616-name-a-hidden-edit-after-a-failed-child Name a hidden edit after a failed child

## Description

Gap, reproduced during T-609 at f7fb454 with that change, on Linux, with the real CLI and a
scripted child. The child edits a tracked file, hides it with `git update-index
--skip-worktree`, and exits with code 3. The loop ends as `child_failed` with
`git.clean: true` and does not mention the file. The next loop takes the hidden edit for the
user's own and can succeed beside it. A visible edit shows in `git.clean`, and the next loop
refuses it.

The failure itself is reported, so nothing passes that should not. The user can miss that the
worktree differs from the commit.

The same gap exists for new files (T-615). A child that hides a new file with a new ignore rule and
exits nonzero gets a `child_failed` report that does not name the file, and the next loop takes the
file for the user's own.

Outcome: after a failed child, the report names the edits and the new files that the child hid from Git.

## Acceptance

- After `child_failed`, the terminal output and the result file name the hidden file, and the outcome stays `child_failed`.
- It also names a new file that the child hid with a new ignore rule.
- Hidden edits and ignored files from before the child are not named.
- The JSON contract does not change.

## Verification Notes

- Real CLI with a scripted child that hides an edit and exits nonzero, sequential and parallel, with a visible edit as the control.
- The same with a child that hides a new file through `.git/info/exclude`.

## Implementation Notes
