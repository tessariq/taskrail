---
id: T-517-recover-after-a-concurrent-save
title: Recover after a file was saved during a transaction
status: todo
priority: low
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-26T04:40:47Z"
---

# T-517-recover-after-a-concurrent-save Recover after a file was saved during a transaction

## Description

Bug, reproduced at 5841f22 while working on T-502. If a transaction is interrupted
before it publishes anything, and an editor saves one of its files by rename meanwhile,
`recover --apply` refuses with "holds neither recorded original nor candidate state".
Restoring the exact original bytes by rename does not help, because recovery also
compares the file identity. Every command stays blocked, although no file was changed by
Taskrail and nothing was lost. It needs a kill and a save at the same moment, so it is rare.

A related case, found by review of T-512: an editor saves a skill during an upgrade and
the rollback cannot finish. The rollback may already have removed the visible backup, so
the replaced edit is only in `.git/taskrail/transactions/<id>/originals/`.

Review of T-504 found a third case: if a member changes between the first observation of
the transaction and its journal, the result is `rollback_failed`, and the repository
stays blocked until the exact original state is restored. The foreign bytes are kept.

Outcome: the user can always leave a pending recovery without losing the newer file.

## Acceptance

- When no transaction byte reached the worktree, recovery can clear the fence and keeps the newer file.
- When some did, the refusal names each file and the steps that let recovery finish, and those steps work.
- Rollback and recovery look for conflicts before they remove a skill backup.
- Recovery never overwrites bytes it did not record.

## Verification Notes

- Kill a refresh in phase `prepared` and in phase `publishing`, replace a member by rename, then recover.

## Implementation Notes
