---
id: T-507-warn-about-local-head-drift
title: Warn when a local plan was made for other history
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T16:07:00Z"
completion_id: "6095e77ecc88d903ce01be8a25508c7e"
last_verification_id: "672f1a62d1d73cc200fd488c74858b89"
last_verification_result: pass
last_verified_at: "2026-12-26T16:07:00Z"
last_verified_completion_id: "6095e77ecc88d903ce01be8a25508c7e"
---

# T-507-warn-about-local-head-drift Warn when a local plan was made for other history

## Description

Bug, reproduced at 13417a4 by the final acceptance check. The spec requires the
non-gating warning `local_head_drift` when branch or `HEAD` differ from the origin
record of a local plan. No command emits it: after a commit or a branch switch,
`validate`, `status` and `next` return `warnings: []`. Only `local status` reports
the drift. The source contains the decoder and the registry entry, but no producer.

Outcome: a user whose local plan was made for other source history is told so.

## Acceptance

- Each command that the machine companion lists for `local_head_drift` emits the exact warning with drift and none without it, and prints it in text output on stderr.
- The warning changes no exit code and blocks no work or promotion.
- Committed storage never emits it, and a missing or detached `HEAD` is reported as the companion defines.

## Verification Notes

- Real CLI: no drift, a new commit, a branch switch, a detached `HEAD`, and unrelated history, in text and JSON.

## Implementation Notes

- 2026-12-26T16:06:59Z: Commands observe local_head_drift once before they run, with the snapshots and guard of local status. Argument refusals by cobra, pending recovery, and committed storage stay silent. T-531 holds the rare wrong reads that local status shares.
- 2026-12-26T16:07:00Z: verification pass id 672f1a62d1d73cc200fd488c74858b89 previous none completion 6095e77ecc88d903ce01be8a25508c7e
