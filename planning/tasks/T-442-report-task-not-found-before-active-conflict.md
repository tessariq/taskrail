---
id: T-442-report-task-not-found-before-active-conflict
title: Report task_not_found before an active-task conflict in start
status: completed
priority: low
spec_ref: specs/v0.5.0.md#uniform-agent-machine-results
dependencies: []
updated_at: "2026-12-29T18:05:07Z"
completion_id: "6279b2a0d143efe6313286763fb95482"
last_verification_id: "24fc88d60a6220768e3b3284d5703209"
last_verification_result: pass
last_verified_at: "2026-12-29T18:05:07Z"
last_verified_completion_id: "6279b2a0d143efe6313286763fb95482"
---

# T-442-report-task-not-found-before-active-conflict Report task_not_found before an active-task conflict in start

## Description

Bug. While another task is in progress, `taskrail start T-999-missing` returns
`invalid_status` "task ... is already active" instead of `task_not_found`. The
caller is told to finish another task when the real error is a wrong ID. Found in the 2026-10-31 critical review of the loop family at 5672a13.

## Acceptance

- `start <unknown-id>` returns `task_not_found` whether or not another task is active.

## Verification Notes

- Smoke test with one active task and an unknown ID.

## Implementation Notes

- 2026-12-29T18:05:06Z: start looks up the task before it checks for an active one, so an unknown ID returns task_not_found in both states; known tasks and the active task keep the invalid_status refusal.
- 2026-12-29T18:05:07Z: verification pass id 24fc88d60a6220768e3b3284d5703209 previous none completion 6279b2a0d143efe6313286763fb95482
