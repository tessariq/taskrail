---
id: T-464-decide-workspace-root-containment-by-identity
title: Decide workspace-root containment by directory identity
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-433-refuse-result-files-aliasing-repository-by-identity
updated_at: "2026-12-24T01:27:36Z"
---

# T-464-decide-workspace-root-containment-by-identity Decide workspace-root containment by directory identity

## Description

Bug, reproduced with a dry run on Linux during T-433.
`validateParallelWorkspaceRoot` (internal/taskrail/loop_dry_run.go) decides
whether `--workspace-root` lies inside the repository by comparing path strings.
`validateTargetPath` already refuses symlinks and letter-case variants, but a
bind mount of `planning/artifacts/ws` is accepted, so worker clones could be
created inside the worktree or Git directory. A Windows 8.3 short name or a
second drive or share name should pass too; that is read from the code only. T-433 added
`durablefs.DirectoryWithinAny`, which compares directory identity.

## Acceptance

- `--workspace-root` refuses a directory inside the worktree, Git directories or managed directories by directory identity, with the existing `invalid_arguments` code.
- A private directory outside the repository, including a sibling sharing its name prefix, is still accepted.

## Verification Notes

- Unit test for the refused and accepted roots; manual check with a real bind mount on Linux.

## Implementation Notes
