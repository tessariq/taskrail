---
id: T-431-bound-loop-child-timeout-when-descendant-holds-output
title: Bound loop child timeout when a descendant holds output
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-23T21:27:32Z"
completion_id: "fa9ba2d5b5c83f535e8d94ee319349bb"
last_verification_id: "604a295e89670ea4ce192ea7ae1e37a1"
last_verification_result: pass
last_verified_at: "2026-12-23T21:27:32Z"
last_verified_completion_id: "fa9ba2d5b5c83f535e8d94ee319349bb"
---

# T-431-bound-loop-child-timeout-when-descendant-holds-output Bound loop child timeout when a descendant holds output

## Description

Bug. `--timeout` does not bound a child whose detached descendant keeps the
stdout pipe open, and the coordinator busy-spins while waiting. With
`--timeout 2s` and child `sh -c 'setsid sleep 8 & exit 0'` the launch returned
after 8.0 s using 5.6 s of CPU; with a long-lived daemon instead of `sleep` it
never returns. The spec disclaims detecting a deliberate setsid escape, not
hanging on one.

Cause: in `launchLoopChild` (internal/taskrail/loop_launch.go) the select keeps
picking the closed context Done channel while the stream copy blocks, and
nothing closes the parent read ends or sets `cmd.WaitDelay` after the deadline. Found in the 2026-10-31 critical review of the loop family at 5672a13.

## Acceptance

- After the deadline plus the specified 10 s termination grace, the coordinator closes its pipe read ends and returns even if a descendant still holds them.
- Waiting does not busy-loop.
- The outcome is `child_failed` with the timeout process violation.

## Verification Notes

- Unit test with the setsid grandchild, asserting elapsed time below timeout+grace+epsilon and bounded CPU.

## Implementation Notes

- 2026-12-23T21:27:31Z: The loop supervisor handles its deadline or interrupt once, then closes pipes still held about 10 s later. A parallel batch stops without publishing when a conflict child or candidate check is abandoned this way.
- 2026-12-23T21:27:32Z: verification pass id 604a295e89670ea4ce192ea7ae1e37a1 previous none completion fa9ba2d5b5c83f535e8d94ee319349bb
