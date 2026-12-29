---
id: T-620-bound-loop-memory-beside-large-files
title: Bound loop memory beside large files
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-29T02:50:26Z"
---

# T-620-bound-loop-memory-beside-large-files Bound loop memory beside large files

## Description

Found at a7a0db4 by the second QA round, on Linux with the real CLI. T-609 made it worse. Peak
memory of a loop beside one 300 MiB file:

| File | Run | Before T-609 | a7a0db4 |
|---|---|---|---|
| flagged with `skip-worktree` | sequential, no `--check` | 16 MB | 620 MB, in another run 1,219 MB |
| flagged with `skip-worktree` | sequential, `--check` | 617 MB | 1,222 MB |
| flagged with `skip-worktree` | parallel | 17 MB | 619 MB |
| ignored | sequential, `--check` | 617 MB | 618 MB |

Without a large file, a loop needs 17 MB. A run beside a 1 GiB flagged file was killed for lack
of memory on a machine with 4 GB. Large flagged files are rare. Until this is fixed, keep such a
file outside the worktree.

Outcome: the memory of a loop does not grow with the size of a file in the worktree.

## Acceptance

- A loop beside a 300 MiB flagged or ignored file, with and without `--check`, needs about as much memory as one without it.
- Edits that a child hides are still refused, and the check still notices a changed ignored file.

## Verification Notes

- Measure peak memory with `/usr/bin/time` for each case, before and after.

## Implementation Notes
