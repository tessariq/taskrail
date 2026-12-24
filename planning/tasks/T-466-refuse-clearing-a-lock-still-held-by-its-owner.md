---
id: T-466-refuse-clearing-a-lock-still-held-by-its-owner
title: Refuse to clear a lock whose owner still holds it
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies:
    - T-460-refuse-remaining-direct-writers-under-a-delegated
updated_at: "2026-12-24T02:11:30Z"
---

# T-466-refuse-clearing-a-lock-still-held-by-its-owner Refuse to clear a lock whose owner still holds it

## Description

Bug, reproduced on Linux during T-460. `lock clear` decides whether the owner is
alive from its hostname and PID only. Run in a new PID namespace with the same
hostname (`unshare --user --map-root-user --pid --fork taskrail lock clear …`),
it cannot see the coordinator's PID and removes the lock of a loop that is still
running. Another writer can then run beside that loop. `recover
--take-over-lock` uses the same check, but was not shown to remove a live loop's
lock: without a retained transaction it stops with `invalid_arguments`.

A delegated loop's owner already holds a kernel file lock on its record (T-430).
Delegated writers use it to prove the owner dead; `lock clear` does not consult it.

Seen in the source but not reproduced: `repolock.Clear` checks the record and then
removes it by path. If another clear and a new writer's acquisition land between
those two steps, it removes the new writer's lock.

## Acceptance

- `lock clear` and `recover --take-over-lock` refuse with `lock_held` when the owner's kernel lock on the record is positively held, even if its PID is not visible.
- A record whose liveness is unknown, such as one on a filesystem without `flock` or one written by a writer that holds no kernel lock, stays clearable as today.
- A dead coordinator's lock can still be cleared and taken over.
- Clearing never removes a record other than the one it checked, even if a new writer acquires the lock in between.

## Verification Notes

- Process test in `internal/repolock`: hold a delegated record from a helper process, make its recorded PID look dead, and check that clearing refuses until the helper exits.
- Manual on Linux: clear a live loop's lock through `unshare --pid`; expect `lock_held`.

## Implementation Notes
