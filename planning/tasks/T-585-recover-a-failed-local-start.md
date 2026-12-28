---
id: T-585-recover-a-failed-local-start
title: Recover a failed local start
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-28T04:04:06Z"
---

# T-585-recover-a-failed-local-start Recover a failed local start

## Description

Bug, reproduced at 1335f4f with the real CLI. When `init --local` fails in the middle, for
example on a full disk or because one rename is refused, its transaction can stay for
`recover`. The command then still deletes the empty directories that it had created. Recovery
compares their identity, no longer recognizes them, and refuses:

- `planning/NOTES.md holds neither recorded original nor candidate state`
- `completed recovery marker disagrees with the current set`

From then on every plan command reports `recovery_pending`, and `lock status` repeats a step
that cannot work. Only moving `.git/taskrail/transactions` away helps, and the message advises
against that. No user file was lost.

From the source: `cleanupEmptyLocalInitDirectories` runs after every failure, also when a
transaction is retained.

A full disk or a refused rename is uncommon, but the project is blocked and no printed step
helps. The kill cases of T-513 do not reach this code.

Outcome: after a failed local start, either nothing is left or the printed recovery works.

## Acceptance

- After a failure at any rename, link, or write of `init --local`, with and without `--with-skills`, the printed steps lead to a repository in which `init --local` runs again.
- A failure whose rollback completed still leaves no empty directories.
- A repository that an older build left in this state recovers too, if that needs no separate mechanism. Otherwise the message names a step that works.

## Verification Notes

- Make each `renameat` and `linkat` call fail once with `strace -e inject`, follow the printed steps, and run the command again. Repeat on a small file system that is almost full.

## Implementation Notes
