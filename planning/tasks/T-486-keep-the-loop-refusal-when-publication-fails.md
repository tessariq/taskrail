---
id: T-486-keep-the-loop-refusal-when-publication-fails
title: Keep the loop refusal when publication fails
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-25T01:28:56Z"
---

# T-486-keep-the-loop-refusal-when-publication-fails Keep the loop refusal when publication fails

## Description

Bug, reproduced with the real CLI in the review of T-483. If a loop is refused and
the result file then cannot be written, for example in a read-only directory, the
terminal shows only the publication error. The user fixes the directory and then
meets the original refusal. T-483 fixed this for refusals made before the implicit
local bootstrap. A failed bootstrap and later refusals, such as a dirty worktree,
still lose their reason in `runLoopWithResultFile` (cmd/taskrail/loop.go).

Outcome: a loop whose result file cannot be written still says why it was refused.

## Acceptance

- With an unwritable destination, a loop refused for a dirty worktree names both the publication error and the refusal, with code `result_file_publish_failed`.
- A failed local bootstrap does the same.
- A loop that ran a child still prints its diagnostic once.

## Verification Notes

- Extend the "failed publication" case in `cmd/taskrail/loop_result_file_test.go`.

## Implementation Notes
