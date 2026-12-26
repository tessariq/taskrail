---
id: T-506-print-a-lock-recovery-that-works
title: Print a lock recovery command that works
status: completed
priority: high
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-26T14:09:22Z"
completion_id: "683164902eeaa21b00e5eb848a642ee0"
last_verification_id: "6f6990407bd2792c3d09bb145b601179"
last_verification_result: pass
last_verified_at: "2026-12-26T14:09:22Z"
last_verified_completion_id: "683164902eeaa21b00e5eb848a642ee0"
---

# T-506-print-a-lock-recovery-that-works Print a lock recovery command that works

## Description

Bug, reproduced at 13417a4 by the final acceptance check. After a loop coordinator
was killed, `taskrail lock status` prints a `recover:` command that always fails with
`no retained transaction … is present` and leaves the lock held. `docs/loop.md`
correctly says to use `taskrail lock clear`, which `lock status` does not mention.
Loop locks always have a transaction ID, even when no transaction is retained, and
the text output decides by that ID alone.

Outcome: the command that `lock status` prints is the one that works.

## Acceptance

- Without a retained transaction, `lock status` prints the `lock clear` command, with the condition that the owner is gone.
- With a retained transaction, it still prints the `recover` command, and that command works.
- When it cannot tell, it says so and names both steps in a safe order.
- The `recover` error for a missing transaction names `lock clear`.

## Verification Notes

- Real CLI: kill a sequential and a parallel coordinator, run exactly the printed command, then start a new loop; the same for an interrupted writer with a retained transaction.

## Implementation Notes

- 2026-12-26T14:09:22Z: lock status checks what is retained, previews the recovery, and prints a command only when it works; lock and recovery errors lead to it.
- 2026-12-26T14:09:22Z: verification pass id 6f6990407bd2792c3d09bb145b601179 previous none completion 683164902eeaa21b00e5eb848a642ee0
