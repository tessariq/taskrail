---
id: T-439-detect-state-projection-drift-in-checks
title: Detect STATE.md projection drift in checks
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#canonical-transition-order
dependencies: []
updated_at: "2026-12-29T17:26:00Z"
completion_id: "8c7ba5ca70bbdc9e8fd171f7134b21c9"
last_verification_id: "84e09ac009abec531ef0fb238b76da2a"
last_verification_result: pass
last_verified_at: "2026-12-29T17:26:00Z"
last_verified_completion_id: "8c7ba5ca70bbdc9e8fd171f7134b21c9"
---

# T-439-detect-state-projection-drift-in-checks Detect STATE.md projection drift in checks

## Description

Design risk. A hand edit of a task's `status: todo` to `completed` passes
`taskrail validate`; a completed task with no `completion_id` looks like the
allowed legacy case, and the stale STATE.md counts are reported only by
`taskrail repair` as a body diff. No hook, script or CI job runs that drift
check, so hand edits that AGENTS.md forbids can land unnoticed. Changing CI or
hooks needs maintainer approval. Found in the 2026-10-31 critical review of the loop family at 5672a13.

## Acceptance

- One check fails when `taskrail repair` would change STATE.md (a validate signal or a dedicated command).
- The check runs in the CI planning lane and the opt-in pre-commit hook.
- The docs state the limit: the check detects projection drift, not who made a transition.

## Verification Notes

- Hand-edit a status in a temp repo and confirm the check fails; confirm a clean repo passes.

## Implementation Notes

- 2026-12-29T17:25:59Z: task check:state already fails on projection drift, in the pre-commit hook and in both CI lanes (284a9d6a). This change documents its limit.
- 2026-12-29T17:26:00Z: verification pass id 84e09ac009abec531ef0fb238b76da2a previous none completion 8c7ba5ca70bbdc9e8fd171f7134b21c9
