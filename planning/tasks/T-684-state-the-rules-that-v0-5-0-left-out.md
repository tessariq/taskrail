---
id: T-684-state-the-rules-that-v0-5-0-left-out
title: State the rules that the v0.5.0 spec left out
status: todo
priority: medium
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:43:00Z"
---

# T-684-state-the-rules-that-v0-5-0-left-out State the rules that the v0.5.0 spec left out

## Description

From the fourth round of the v0.5.0 spec review. The program behaves as intended in these cases, but the
v0.5.0 spec does not state the rule or states it incompletely. v0.6.0 builds on that text.

- CONS-301: a task that is not ready is blocked and verified as failed without a start. The skills use this path, and the list of lifecycle branches lacks it, also in `docs/workflow/autonomous-contract.md`.
- CONS-302: spec reviews with schema 1 stay readable but can no longer be published.
- CONS-304: one upgrade command lacks `--confirm-quiescent`.
- CONS-305: the sections of an imported v2 task have a fixed order, and other level-2 headings are refused.
- ADDS-302: how a person edits the spec text and the notes of a local plan.
- GAPS-303: what a killed loop leaves behind.
- GAPS-304: Git must not convert the line endings of published reviews.
- GAPS-305: whether the list of violation codes is complete.
- GAPS-306: the meaning and the order of the six drift values of `local status`.
- ADV-304: which existing planning and spec files a child of a loop must not change.
- ADV-305: which verification `STATE.md` shows after a parallel batch.

Outcome: the v0.6.0 spec states each of these rules as the program applies it.

## Acceptance

- Each case above has one rule in the v0.6.0 spec or its machine contract, and the documentation agrees.
- Where the maintainer wants another behavior, a separate task covers the change.

## Verification Notes

- Compare each rule with the real CLI.

## Implementation Notes
