---
id: T-587-check-beside-files-that-cannot-be-read
title: Run a check beside files that cannot be compared
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-28T04:04:09Z"
---

# T-587-check-beside-files-that-cannot-be-read Run a check beside files that cannot be compared

## Description

Bug, reproduced at 1335f4f with the real CLI. With `--check`, a sequential loop compares the
worktree before and after the check, ignored files included. A socket, a named pipe, or a file
that cannot be read stops that comparison, for example the socket of a development server or a
database directory of another user. The child has already run and its task is delivered. The
loop then ends as `check_failed` without starting the check, and every later loop does the same.

Parallel loops with local delivery pass there. Review delivery refuses at the start.

No work is lost and no failure is reported as success. Moving the file away avoids it.

Outcome: such a file does not cost a delivered task its check.

## Acceptance

- With an ignored socket, named pipe, or unreadable file, the check runs, or the loop and its dry run refuse before the first child and name the file.
- A check that changes a comparable file is still caught.
- `docs/loop.md` states what is not compared.

## Verification Notes

- Real CLI: a sequential loop with `--check` beside each kind of file.

## Implementation Notes
