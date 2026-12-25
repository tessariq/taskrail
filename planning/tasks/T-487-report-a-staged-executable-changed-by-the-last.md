---
id: T-487-report-a-staged-executable-changed-by-the-last
title: Report a staged executable changed by the last loop child
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-471-freeze-the-loop-prompt-source-for-the-whole
updated_at: "2026-12-25T02:31:31Z"
---

# T-487-report-a-staged-executable-changed-by-the-last Report a staged executable changed by the last loop child

## Description

Bug, reproduced on Linux with the real CLI at d9a86c0 while fixing T-471. If the
last child of a sequential loop replaces the staged Taskrail executable
(`$TASKRAIL`), the loop reports `iteration_limit`, exits 0 and prints
`violations: none`. The staged files and the mutation lock stay behind, so the
next writer refuses because the lock is held.

`checkLoopIntegrity` cannot notice, because `loopPostflightMutations` passes the
same identity as `Executable` and `ExpectedExecutable`. `runLoop` also discards
the error of `ownership.close()`, which does detect the change but then skips the
lock release. Only a later child in the same loop reports `executable_changed`.
Parallel workers already report the failed close as `worker_cleanup_failed`.

Outcome: a sequential loop whose child changed the staged executable never ends as
a success.

## Acceptance

- A sequential loop whose last child replaces, edits, or deletes the staged executable ends with `invalid_postflight` and `executable_changed` in the result file and terminal report.
- The mutation lock is released, or the report says that it stays held and how to clear it.
- A child that leaves the executable alone keeps its outcome, and a change is reported once.

## Verification Notes

- Run a one-iteration loop whose child completes its task and then replaces `$TASKRAIL`; check the outcome, the exit code, and `lock status`.
- Repeat with an edited and a deleted executable, and with an unchanged one.

## Implementation Notes
