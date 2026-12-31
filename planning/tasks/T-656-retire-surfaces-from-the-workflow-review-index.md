---
id: T-656-retire-surfaces-from-the-workflow-review-index
title: Retire surfaces from the workflow review index
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2026-12-31T19:46:41Z"
---

# T-656-retire-surfaces-from-the-workflow-review-index Retire surfaces from the workflow review index

## Description

From the v0.5.0 spec review (GAPS-008). The workflow review index holds at most 256 surfaces, and no
step removes one, even if the surface no longer exists. A full index refuses every new surface.

Outcome: a project can keep its workflow review memory usable.

## Acceptance

- A reviewed step retires a surface without unresolved findings, and the report records it.
- Finding numbers are never reused, and unresolved findings are never dropped.

## Verification Notes

- Real CLI: fill the index, retire a surface, publish a new one, and try to retire one with an open finding.

## Implementation Notes
