---
id: T-640-report-unrelated-edits-of-a-conflict-child
title: Report unrelated edits of a conflict child
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-30T00:29:27Z"
---

# T-640-report-unrelated-edits-of-a-conflict-child Report unrelated edits of a conflict child

## Description

Found by the T-174 gate check and reproduced with the real CLI at 11e7d29. A conflict child of a
parallel loop removes a product file that had no conflict. The batch reports `batch_pass`, and the
change of the worker is missing from the result. T-583 checks only plan files, on purpose, because a
resolution may need changes in other product files. For v0.5.0 the limit is documented.

Outcome: an operator sees when a conflict child changed files that had no conflict.

## Acceptance

- The result of the batch names each such file and its candidate.
- A resolution that needs such a change still works.

## Verification Notes

- Real CLI: a conflict child that restores, edits, and removes a file without a conflict, and a control that resolves only the conflict.

## Implementation Notes
