---
id: T-681-publish-a-review-after-a-prompt-change
title: Publish a review after a prompt change
status: todo
priority: medium
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:42:57Z"
---

# T-681-publish-a-review-after-a-prompt-change Publish a review after a prompt change

## Description

From the v0.5.0 spec review (ADV-301), which reproduced it with the real CLI. `review publish --type spec`
compares the prompt of every round with the current template. If a prompt changes between two rounds, for
example through a Taskrail update, the complete review can no longer be published, because the earlier
rounds cannot be repeated on their old spec. A review that leaves out the earlier rounds and their
findings passes.

Outcome: a changed prompt does not make an honest review history impossible to publish.

## Acceptance

- Only the final round must match the current template. Earlier rounds keep their recorded template as a claim.
- The spec states the rule.

## Verification Notes

- Real CLI: two rounds, a changed prompt, a third round, then `review publish --dry-run` with all three.

## Implementation Notes
