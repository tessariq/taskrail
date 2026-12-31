---
id: T-654-list-published-reviews
title: List published reviews
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2026-12-31T19:46:38Z"
---

# T-654-list-published-reviews List published reviews

## Description

From the v0.5.0 spec review (ADDS-003). No command lists the published reviews, and skills must not
open managed files directly.

Outcome: a user or agent can find a published review without knowing its path.

## Acceptance

- A read-only list shows path, type, subject, digest, and whether the review still matches its subject.

## Verification Notes

- Real CLI: list current and outdated reviews of each type in committed and local storage.

## Implementation Notes
