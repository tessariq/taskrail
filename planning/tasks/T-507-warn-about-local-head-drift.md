---
id: T-507-warn-about-local-head-drift
title: Warn when a local plan was made for other history
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T03:25:28Z"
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
