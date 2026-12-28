---
id: T-510-remove-temporary-files-after-recovery
title: Remove temporary files after a recovered upgrade
status: completed
priority: low
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-28T00:52:22Z"
completion_id: "4b660e48d7f85d6ea448bfc1a95cfcb2"
last_verification_id: "d47b464db90d744cac9d2a7006424395"
last_verification_result: pass
last_verified_at: "2026-12-28T00:52:22Z"
last_verified_completion_id: "4b660e48d7f85d6ea448bfc1a95cfcb2"
---

# T-510-remove-temporary-files-after-recovery Remove temporary files after a recovered upgrade

## Description

Bug, seen once at 13417a4 by the final acceptance check. One upgrade that was killed
with SIGKILL left `planning/.taskrail-durable-<id>` behind after `recover --apply`
had restored the original files. The repository is valid, but the leftover file is
visible to Git.

T-506 showed that such a file does more harm: it can block the next workflow publication
("worktree is not clean") and the next `init --local` ("mixed committed/local state")
until the user deletes it by hand.

A killed `local promote --apply` can leave such a file too (reported with T-509).

Measured at e8ee27a: when `local promote --apply` is killed before the link that publishes a
file in `specs/`, `recover --apply` succeeds. Then `validate`, `status`, `next`, `task new`,
`local promote`, and `init --local` all refuse with `mixed committed/local Taskrail state`
and name no step. This blocks the project after a recovery that reported success, so the
task is part of the release gate.

Outcome: a completed recovery leaves no temporary files of its transaction.

## Acceptance

- After recovery from a kill at any point of an upgrade or a local promotion, no `.taskrail-durable-*` file of that transaction remains.
- Recovery deletes only files that provably belong to the recovered transaction.
- After such a recovery, `validate` passes and the interrupted command can run again. A local start is covered too.

## Verification Notes

- Kill an upgrade at every publication step, recover, and compare the tree with the original.

## Implementation Notes

- Recovery itself removes these files since T-513. This task adds the case that no recovery can
  handle: a file that an older build left behind. Its name proves nothing, so it stays, and the
  refusal that it causes names the file and a step.
- 2026-12-28T00:52:22Z: Recovery removes its own temporary files since T-513. A refusal caused by a file that an older recovery left behind now names the file and a step.
- 2026-12-28T00:52:22Z: verification pass id d47b464db90d744cac9d2a7006424395 previous none completion 4b660e48d7f85d6ea448bfc1a95cfcb2
