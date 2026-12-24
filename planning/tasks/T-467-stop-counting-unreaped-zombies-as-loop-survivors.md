---
id: T-467-stop-counting-unreaped-zombies-as-loop-survivors
title: Stop counting unreaped zombies as loop survivors
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-461-stop-parallel-batches-after-surviving-children
updated_at: "2026-12-24T05:32:21Z"
---

# T-467-stop-counting-unreaped-zombies-as-loop-survivors Stop counting unreaped zombies as loop survivors

## Description

Bug. On Linux, when PID 1 of the container never reaps orphans, a loop child's
killed or exited descendant stays a zombie in the child's process group.
Taskrail reaps only the leader, and signal 0 to that group keeps succeeding, so
cleanup waits both graces (about 20 seconds) and reports `survivors` and
`containment_failed`. A zombie cannot write anything.

Reproduced during T-461 review, at bd3eca0 and with T-461:
`TestLoopLaunchChildTerminatesDescendantsAfterLeaderExit` fails when the test
binary runs as PID 1 of a new PID namespace, with the leftover in state `Z`.
From source, a sequential task that passed becomes `child_failed` this way.
Since T-461 a parallel batch also stops, instead of losing one candidate.

Outcome: a process group whose remaining members are all zombies counts as
ended, for sequential children, workers, integration children, and checks.

## Acceptance

- With an unreaped descendant in the group, a valid child keeps its own outcome, and cleanup does not wait out both graces.
- A group that still has a live member reports survivors as before, including one owned by another user.
- If a member's state cannot be read, the group still counts as alive.

## Verification Notes

- Run the reproduction above under `sudo unshare -pf --mount-proc`; find a form that CI can run without privileges.
- Reading process state from `/proc` works for any PID 1. Calling `wait4` on the group only helps when Taskrail itself adopts the orphans.

## Implementation Notes
