---
id: T-570-end-a-loop-cleanly-when-its-terminal-closes
title: End a loop cleanly when its terminal closes
status: todo
priority: high
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-27T11:51:58Z"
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
