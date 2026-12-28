---
id: T-513-recover-half-published-files
title: Recover a transaction killed while publishing a new file
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-28T00:24:30Z"
completion_id: "bb9cf32bba23c03dca398fcea0bffa78"
last_verification_id: "34bd22d01b987cff80a02e97ba670a1c"
last_verification_result: pass
last_verified_at: "2026-12-28T00:24:30Z"
last_verified_completion_id: "bb9cf32bba23c03dca398fcea0bffa78"
---

# T-513-recover-half-published-files Recover a transaction killed while publishing a new file

## Description

Bug, reproduced at 5841f22 while working on T-502. A kill at some publication steps
leaves a repository that no command can repair. The transaction publishes each new
file through a staged `.taskrail-durable-<id>` file, and recovery does not know it:

- Killed between the hard link and the removal of the staged name, both names share
  one file. `lock status` or `recover --apply` refuses with "has 2 links". A forced
  local skill refresh has one such moment per edited skill.
- The layout 2 upgrade has the same moments, also one per edited skill (T-512).
- Killed while staging a file in `.git/taskrail/transactions/`, every command reports
  "repository recovery is pending", but there is no transaction to recover.
- Killed while staging a skill, `recover` succeeds, but every later local skill refresh
  refuses the staged file as "adopter-owned content".

Since T-506, `lock status` prints working steps for the second case. The state with two
links still makes every command refuse.

`local promote --apply` publishes its files the same way and has the same moments
(reported with T-509).

The moments are short and no data was lost, but the user must find and delete the
staged file by hand. T-510 covers staged files that stay behind without blocking.

Measured at e8ee27a with a kill at each `unlinkat` call of `local promote --apply`: calls 2 to
6 leave staged files with two links under `.git/taskrail/transactions/`, so every command
says that the transactions cannot be inspected. After calls 10 to 13, `recover --apply`
refuses with "has 2 links". In both cases no plan command works. The message can name the
user's own file instead of the staged one. The task is part of the release gate.

Outcome: `taskrail recover` can finish after a kill at any publication step.

## Acceptance

- After a kill at every publication step of a local init, a local skill refresh, a local promotion, and a layout 2 upgrade, `recover --apply` succeeds and the next command runs.
- Recovery removes only staged files that provably belong to the transaction.
- No edited byte is lost at any step.

## Verification Notes

- Stop an instrumented build after each filesystem step, recover, and run `status` and the interrupted command again.

## Implementation Notes

- 2026-12-28T00:24:30Z: Temporary files carry their transaction and content in the name, and recover removes the proven ones before it clears the fence.
- 2026-12-28T00:24:30Z: verification pass id 34bd22d01b987cff80a02e97ba670a1c previous none completion bb9cf32bba23c03dca398fcea0bffa78
