---
id: T-653-report-the-digests-of-a-workflow-review
title: Report the digests of a workflow review
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2026-12-31T19:46:37Z"
---

# T-653-report-the-digests-of-a-workflow-review Report the digests of a workflow review

## Description

From the v0.5.0 spec review (ADDS-002). For a workflow review, an agent must compute the product digest
and the digest of the derived index by hand, and a refusal does not show the expected value.

Outcome: an agent gets both digests from Taskrail.

## Acceptance

- A read-only command, or the refusal itself, shows the expected and the supplied digest.

## Verification Notes

- Real CLI: publish a workflow review with only the digests that Taskrail reported.

## Implementation Notes
