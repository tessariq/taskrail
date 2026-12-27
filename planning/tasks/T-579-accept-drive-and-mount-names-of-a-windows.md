---
id: T-579-accept-drive-and-mount-names-of-a-windows
title: Accept drive and mount names of a Windows folder
status: todo
priority: low
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies:
    - T-576-enter-a-repository-through-any-name
updated_at: "2026-12-27T23:03:14Z"
---

# T-579-accept-drive-and-mount-names-of-a-windows Accept drive and mount names of a Windows folder

## Description

Left over from T-576, which resolves letter case, Unicode forms, junctions, and short
names. Two other names of a Windows folder behave differently. Both are read from the code
and not reproduced:

- A volume without a drive letter that is mounted in a folder, such as `C:\data`. Every
  command in a repository on it should refuse with `special or non-directory entry`, because
  no path avoids the mount point. v0.4.0 had no such check.
- A drive letter made by `subst`, or for a network share. Commands work there and use the
  same lock file, but they keep `X:\repo` as the root. A local plan that was started under
  the other name should refuse with `local origin does not match the effective Git worktree`.

Entering the folder by the path that was used first avoids the second case. Nothing avoids
the first one, except giving the volume a drive letter. No work is lost.

Outcome: a repository on such a volume or drive works, with one identity for each folder.

## Acceptance

- Commands work in a repository on a volume that is mounted in a folder and has no drive letter.
- A local plan works from the folder's own path and from a `subst` drive for it.
- Mount points and junctions inside the repository at or above managed files are still refused.

## Verification Notes

- Reproduce both cases with the real CLI on Windows before changing anything. `cmd.exe` cannot
  work in a network path, so a mapped network drive has to keep its letter for child processes.

## Implementation Notes
