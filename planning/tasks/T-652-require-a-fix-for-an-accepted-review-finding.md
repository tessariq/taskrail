---
id: T-652-require-a-fix-for-an-accepted-review-finding
title: Require a fix for an accepted review finding
status: todo
priority: medium
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2026-12-31T19:46:36Z"
---

# T-652-require-a-fix-for-an-accepted-review-finding Require a fix for an accepted review finding

## Description

From the v0.5.0 spec review (ADV-001, GAPS-004), reproduced with the real CLI. `review publish` accepts
a high finding of the final round as `accepted` although the spec did not change. The decomposition
gate has the same gap for `resolved`. v0.5.0 documents what the gate checks.

Outcome: an accepted high or medium finding cannot pass the review gate without a later changed round.

## Acceptance

- Publication and decomposition refuse an accepted high or medium finding without a later round over another spec digest.
- The last decomposition review follows the same rule, and published v0.5 reviews stay readable.

## Verification Notes

- Real CLI: publish bundles with an accepted finding in the final round, and in an earlier round with and without a spec change.

## Implementation Notes
