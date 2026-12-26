---
id: T-532-test-lock-times-after-a-clock-change
title: Test lock times after the clock was set back
status: todo
priority: low
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies:
    - T-527-get-past-a-reused-lock-pid
updated_at: "2026-12-26T16:13:32Z"
---

# T-532-test-lock-times-after-a-clock-change Test lock times after the clock was set back

## Description

Test gap, found by the CI watcher after T-527; no bug is known. When a lock is taken,
`ownerStartedAt` in `internal/repolock/process.go` never dates it before the start of
its own owner, even if the clock was set back since that process started. No test calls
it with such a clock.

If it broke, a live owner would look newer than its lock. On Windows no kernel lock
backs up that comparison, so `lock clear` could remove the lock of a running process,
and two writers could run at once. On macOS the kernel lock still protects an owner
that holds it. T-530 covers only Linux.

Outcome: a change that dates a lock before its owner's start fails a test.

## Acceptance

- A test fails when the lock's start time can precede the start of its owner after the clock was set back, and passes on Linux, macOS and Windows.
- A lock taken under an unchanged clock still records the current time.
- The test does not change the system clock and does not wait for real time to pass.

## Verification Notes

- Remove the correction from `ownerStartedAt` and confirm that the test fails.

## Implementation Notes
