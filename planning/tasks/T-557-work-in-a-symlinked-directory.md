---
id: T-557-work-in-a-symlinked-directory
title: Work in a repository entered through a symlink
status: todo
priority: high
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-27T08:26:22Z"
---

# T-557-work-in-a-symlinked-directory Work in a repository entered through a symlink

## Description

Regression from v0.4.0, reproduced twice on Linux with the real CLI at e8ee27a by the acceptance
check. When the shell entered the repository through a symlink, for example because the projects
folder is one, every command refuses with `unsafe invocation path: path traversal contains
symlink`. Git and Taskrail v0.4.0 work there. The message names no next step, and no user
document mentions the limit. `cd "$(pwd -P)"` avoids it.

The check protects managed files from being redirected. A symlink above the repository cannot do
that once the invocation directory is resolved to its physical path.

This happens in normal use and blocks the project from that path. It loses nothing.

Outcome: Taskrail works in a repository that was entered through a symlink, with the same result
as from its physical path.

## Acceptance

- From a directory reached through a symlink above or at the repository root, in committed and local storage and in linked worktrees, commands give the same result as from the physical path, including `init`, a writer, `loop`, and the recovery commands.
- Lock and transaction identity is the same from both paths.
- Symlinks inside the repository at or above managed files are still refused as before.
- Relative path arguments still mean what they mean to the shell.

## Verification Notes

- Real CLI: enter a repository through a symlinked parent and a symlinked root, and compare with the physical path. Keep the existing refusal tests for managed paths.

## Implementation Notes
