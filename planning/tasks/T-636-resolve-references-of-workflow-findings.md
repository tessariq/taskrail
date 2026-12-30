---
id: T-636-resolve-references-of-workflow-findings
title: Resolve the references of workflow findings
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#workflow-adversarial-review-memory
dependencies: []
updated_at: "2026-12-30T00:29:23Z"
---

# T-636-resolve-references-of-workflow-findings Resolve the references of workflow findings

## Description

Found by the T-174 gate check with the real CLI at 630fe72f. Workflow review publication accepts
references that do not exist. A finding was published as tracked by `T-777-ghost`, and a high finding
was closed with a review that never existed. A short ID such as `T-001` is accepted too and cannot be
corrected later.

Outcome: a published workflow finding refers only to tasks and reviews that exist.

## Acceptance

- Publication refuses an unknown or short task ID and an unknown review before any write, and names it.
- Reports that are already published stay readable.

## Verification Notes

- Real CLI: publish with each wrong reference and with a valid one, in both storage modes.

## Implementation Notes
