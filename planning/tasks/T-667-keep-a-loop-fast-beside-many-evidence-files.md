---
id: T-667-keep-a-loop-fast-beside-many-evidence-files
title: Keep a loop fast beside many evidence files
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-31T21:05:20Z"
---

# T-667-keep-a-loop-fast-beside-many-evidence-files Keep a loop fast beside many evidence files

## Description

Found at 62813b22 by the acceptance check, on Linux with the real CLI; older versions are as slow.
The time of a loop grows roughly with the square of the number of files in the artifacts directory.
`loop --dry-run` takes 0.4 s with 500 evidence files and 5.6 s with 2,000. A loop of one task takes
17 s with 1,500 files and 0.5 s without any. This is more likely now, because T-647 lets children
leave evidence there. Until it is fixed, delete old evidence and keep test sandboxes outside the
repository.

Outcome: the time grows in proportion to the number of files.

## Acceptance

- Four times as many evidence files take about four times as long, in a dry run and in a loop.
- Changed, deleted, and misplaced evidence is still refused.

## Verification Notes

- Measure a dry run and a one-task loop with 500, 1,000, and 2,000 files, before and after. T-620 covers memory.

## Implementation Notes
