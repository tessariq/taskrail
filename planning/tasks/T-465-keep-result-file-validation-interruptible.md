---
id: T-465-keep-result-file-validation-interruptible
title: Keep result-file validation interruptible on hung mounts
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-433-refuse-result-files-aliasing-repository-by-identity
updated_at: "2026-12-24T01:27:37Z"
---

# T-465-keep-result-file-validation-interruptible Keep result-file validation interruptible on hung mounts

## Description

Regression risk introduced by T-433. On Linux, `ValidateLoopResultFile` searches
the worktree and Git directories for a second mount of the result directory
(`treeContains` in internal/durablefs/containment.go). If an ignored directory
holds a mount whose server never answers, that search blocks and
`taskrail loop --result-file` ignores SIGINT and SIGTERM until it is killed. The
T-433 review reproduced this with a FUSE mount that never replies. A mount that
returns an error is skipped and is not affected.

## Acceptance

- An interrupt during result-file validation ends the command promptly with a non-zero exit and an existing error code, without writing a result file.
- Containment results are unchanged for repositories without a hung mount.

## Verification Notes

- Test that a cancelled context ends the validation; manual check with a FUSE mount that never replies.

## Implementation Notes
