---
id: T-557-work-in-a-symlinked-directory
title: Work in a repository entered through a symlink
status: completed
priority: high
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-27T18:41:49Z"
completion_id: "9e8f826138329efbf28c613fc37c0437"
last_verification_id: "1a0ea5876912a703aad6784e43694e62"
last_verification_result: pass
last_verified_at: "2026-12-27T18:41:49Z"
last_verified_completion_id: "9e8f826138329efbf28c613fc37c0437"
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

- 2026-12-27T18:41:48Z: Discovery resolves the working directory and the links above a named Git directory first, so every entry has one repository, lock, and transaction identity. Links to managed files inside the repository stay refused. main sets PWD to the physical directory for relative arguments. import and retrofit accept absolute paths through a link. Commands refuse inside a bare repository or a submodule's Git directory. Filed T-576.
- 2026-12-27T18:41:49Z: verification pass id 1a0ea5876912a703aad6784e43694e62 previous none completion 9e8f826138329efbf28c613fc37c0437
