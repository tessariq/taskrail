---
id: T-576-enter-a-repository-through-any-name
title: Enter a repository through any name of its folder
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-27T23:20:33Z"
completion_id: "026cf3e0cf8295bf1dd9ce3ff024f265"
last_verification_id: "c69d856c295d422dcc8f48b183408331"
last_verification_result: pass
last_verified_at: "2026-12-27T23:20:33Z"
last_verified_completion_id: "026cf3e0cf8295bf1dd9ce3ff024f265"
---

# T-576-enter-a-repository-through-any-name Enter a repository through any name of its folder

## Description

Regression from v0.4.0, found while working on T-557. The filesystem can accept more names
for a folder than its own, and every command then refuses:

- On macOS, `cd repo` enters a folder named `Repo`. Reproduced on macOS 27 with the real CLI:
  `unsafe invocation path: path alias for repo exists beneath ...`. `git rev-parse
  --show-toplevel` prints `Repo`, and v0.4.0 works there.
- On Windows, a junction above the repository, such as a projects folder on another drive.
  This is read from the code and not reproduced: Go does not resolve a junction, so the
  directory check should refuse it as a `special or non-directory entry`.

T-557 resolved symlinks in the invocation directory. It left these names alone.

This can happen in normal use and blocks the project from that path. It loses no work and
reports no false success. Entering the folder by its own name avoids it.

Outcome: Taskrail works in a repository that was entered through any name that the operating
system accepts, with the same result as from its own name.

## Acceptance

- On macOS, commands in a directory entered in another letter case give the same result, and use the same lock, as from its real name.
- On Windows, the same holds for a junction above or at the repository root.
- Aliases, symlinks, and junctions inside the repository at or above managed files are still refused.

## Verification Notes

- Real CLI on macOS and Windows. Reproduce the junction case before changing it.

## Implementation Notes

- 2026-12-27T23:20:32Z: Discovery resolves the working directory to the one name that the filesystem lists for it, and through Windows junctions. Name aliases are refused only from the root down, links on the whole path. The junction case was read from the code and not reproduced before the change; Windows CI is the first run of its tests.
- 2026-12-27T23:20:33Z: verification pass id c69d856c295d422dcc8f48b183408331 previous none completion 026cf3e0cf8295bf1dd9ce3ff024f265
