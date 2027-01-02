---
id: T-689-say-how-a-workflow-index-differs
title: Say how a workflow index differs
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-02T09:27:57Z"
---

# T-689-say-how-a-workflow-index-differs Say how a workflow index differs

## Description

Found in the v0.5.0 skill evaluation. `review publish` for a workflow review derives the next memory index and
compares its digest with the one in the report. If they differ, it says only
`workflow report index_sha256_after does not match the derived candidate index`. Both evaluated agents hit
this refusal. One of them downloaded Taskrail source code to find the difference.

Outcome: an agent can correct its report from the refusal.

## Acceptance

- The refusal names the first part of the index that differs, or gives the derived digest and a read-only way to see the derived index.
- Nothing is published on a mismatch, as today.

## Verification Notes

- Real CLI: publish a workflow report with one wrong index entry, and correct it from the message alone.

## Implementation Notes
