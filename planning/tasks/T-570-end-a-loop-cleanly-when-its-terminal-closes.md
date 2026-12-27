---
id: T-570-end-a-loop-cleanly-when-its-terminal-closes
title: End a loop cleanly when its terminal closes
status: completed
priority: high
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-27T22:02:04Z"
completion_id: "419cc2b6a77083cd649e4c15f4419a89"
last_verification_id: "0219afdf16f211409445109abbea0cab"
last_verification_result: pass
last_verified_at: "2026-12-27T22:02:04Z"
last_verified_completion_id: "419cc2b6a77083cd649e4c15f4419a89"
---

# T-570-end-a-loop-cleanly-when-its-terminal-closes End a loop cleanly when its terminal closes

## Description

Bug, reproduced on Linux with the real CLI while working on T-554. SIGHUP, which a terminal
sends when its window or SSH connection closes, kills the coordinator at once. `loop
--result-file r.json -- child` that receives SIGHUP while the child runs dies by the signal,
writes no result file, and leaves the repository lock held. Every writer then refuses until
the user runs the printed `lock clear`. `cmd/taskrail/main.go` handles only SIGINT and SIGTERM.

This happens in normal use and blocks the project until the lock is cleared. It loses no
committed work and reports no false success. The child was stopped.

Outcome: a closed terminal ends a loop like Ctrl-C does. A loop started with `nohup` keeps
ignoring the signal.

## Acceptance

- A loop that receives SIGHUP stops its child, writes a requested result file that names the interrupt, releases the lock, and exits non-zero, sequentially and in parallel.
- A loop started with SIGHUP ignored, as `nohup` does, runs to its end.
- The later writes to the closed terminal do not keep the loop from finishing.
- SIGINT, SIGTERM, and commands other than `loop` behave as before.

## Verification Notes

- Real CLI on Linux: send SIGHUP while a child runs, close a real pseudo-terminal, and run under `nohup`; then check the result file, `lock status`, and remaining processes. Say what applies on Windows and macOS.

## Implementation Notes

- 2026-12-27T22:02:03Z: SIGHUP now interrupts loop execution like SIGINT, unless it was ignored at start, as under nohup. The handler belongs to loop alone and stays until the process exits, so a second hangup cannot end cleanup. A child ended by SIGHUP or exit 129 counts as interrupted only if the loop itself was. Limits: a loop on Windows may be ended by the system before cleanup finishes; docs/loop.md says so.
- 2026-12-27T22:02:04Z: verification pass id 0219afdf16f211409445109abbea0cab previous none completion 419cc2b6a77083cd649e4c15f4419a89
