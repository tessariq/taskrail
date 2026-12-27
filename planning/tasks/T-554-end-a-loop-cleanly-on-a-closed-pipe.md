---
id: T-554-end-a-loop-cleanly-on-a-closed-pipe
title: End a loop cleanly when its output pipe closes
status: completed
priority: high
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-27T12:06:52Z"
completion_id: "d43fa4a4daad43aa7c585f768dd8689b"
last_verification_id: "d68454f2364c363e4f678a5d414b8c0a"
last_verification_result: pass
last_verified_at: "2026-12-27T12:06:52Z"
last_verified_completion_id: "d43fa4a4daad43aa7c585f768dd8689b"
---

# T-554-end-a-loop-cleanly-on-a-closed-pipe End a loop cleanly when its output pipe closes

## Description

Bug, reproduced on Linux with the real CLI at e8ee27a by the acceptance check, 5 of 5 runs.
When the reader of the loop's output goes away, as in `taskrail loop ... | head -1` or after
leaving `less`, SIGPIPE kills the coordinator. It writes no result file and leaves the
repository lock held, so every writer refuses until the user runs the printed `lock clear`.
Sequential and parallel runs are affected, and a closed stderr does the same.

Output to `/dev/full` is handled correctly: `child_failed`, a result file, and a released lock.
The spec says that a stream-copy failure fails the iteration.

This happens in normal use and blocks the project. The child was stopped and its partial work
stayed on disk.

Outcome: a closed output stream ends a loop like any other failed stream copy.

## Acceptance

- When stdout or stderr is a closed pipe, the loop stops the child, starts no other task, writes the result file with the outcome of a failed stream copy, releases the lock, and exits non-zero. Parallel runs do the same for their own output.
- A run whose output is read to the end behaves as before.
- Commands other than `loop` may still end quietly on a closed pipe.

## Verification Notes

- Real CLI: pipe sequential and parallel runs with chatty children into `head -1` and into `cat`, close stderr likewise, then check the result file, `lock status`, and remaining processes.

## Implementation Notes

- 2026-12-27T12:06:51Z: The loop now survives a closed stdout or stderr: a child or check that can no longer write fails, the loop writes a requested result file, releases its lock, and exits non-zero. Children keep the default SIGPIPE action. If only the final report cannot be written, no stream copy failed, so the result file and the exit code keep the real outcome, as the machine contract requires. Follow-ups: T-570 (SIGHUP) and T-571 (reason of a failed integration child).
- 2026-12-27T12:06:52Z: verification pass id d68454f2364c363e4f678a5d414b8c0a previous none completion d43fa4a4daad43aa7c585f768dd8689b
