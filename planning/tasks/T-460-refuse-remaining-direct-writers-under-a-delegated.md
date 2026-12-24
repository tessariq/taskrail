---
id: T-460-refuse-remaining-direct-writers-under-a-delegated
title: Refuse remaining direct writers under a delegated environment
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-430-revoke-delegated-writes-of-orphaned-loop-child
updated_at: "2026-12-24T02:49:55Z"
completion_id: "b8bdfd9ac413e0b26a8861cae62013fe"
last_verification_id: "1d00286a89c696d6182d1fd8418104e8"
last_verification_result: pass
last_verified_at: "2026-12-24T02:49:55Z"
last_verified_completion_id: "b8bdfd9ac413e0b26a8861cae62013fe"
---

# T-460-refuse-remaining-direct-writers-under-a-delegated Refuse remaining direct writers under a delegated environment

## Description

Deferred independently meaningful outcome: Some writers take the repository lock directly without checking for a delegated environment. While the loop's lock exists they are refused as lock_held, but after an operator clears a dead coordinator's lock an orphaned loop child can still write tracked state through them. Reproduced at 1c32338: with the TASKRAIL_DELEGATION_* variables set and no lock held, import --apply exits 0 and creates a task, while task new refuses with delegated_write_refused. lock clear and init also run in that environment.

This task owns integrated delivery of the deferred outcome and its invariant after T-430-revoke-delegated-writes-of-orphaned-loop-child's verification.

Outcome: a process that carries a loop's delegated environment can write tracked state only through the delegated lifecycle commands, whether or not the loop's lock still exists.

## Acceptance

- With a delegated environment and no lock held, `import --apply` refuses with `delegated_write_refused` and leaves every tracked byte unchanged.
- Every other command that takes the repository lock without joining it, including `init`, `local promote`, and `lock clear`, either refuses the same way or has a documented reason to stay available.
- Delegated `start`, `complete`, `block`, and `verify` still work under a live coordinator.

## Verification Notes

- Extend the existing delegated-refusal tests with one case per newly guarded writer, comparing repository bytes before and after.
- Manual: kill a coordinator, clear its lock, and run `import --apply` from the orphan's environment; expect a refusal.

## Implementation Notes

- 2026-12-24T02:49:54Z: Every direct lock acquisition in internal/taskrail goes through acquireMutationLock, which refuses a delegated environment with delegated_write_refused even when no lock exists. Any loop variable counts, also empty; TASKRAIL alone does not. lock clear stays available because its closed error list lacks that code; the reason is in docs/commands.md. Follow-up: T-466.
- 2026-12-24T02:49:55Z: verification pass id 1d00286a89c696d6182d1fd8418104e8 previous none completion b8bdfd9ac413e0b26a8861cae62013fe
