---
id: T-605-judge-links-on-a-network-share
title: Judge links in a repository on a network share
status: todo
priority: low
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-28T20:32:20Z"
---

# T-605-judge-links-on-a-network-share Judge links in a repository on a network share

## Description

Found in the review of the junction fix for T-602. Read from the source and the Microsoft
documentation, not reproduced. Writers compare the real path of a file with the repository, and
on Windows two setups could still hide a way out:

- The repository is on a network share, and `planning/tasks` is a junction on the server that
  leads out of the share. A server that cannot name the target below the share may make Windows
  report the junction's own path, so `task new` would write through it.
- A directory of the repository is a link to a sibling folder whose path differs only in letter
  case, such as `C:\w\Repo` beside `C:\w\repo`, where Windows was told to tell them apart. Names
  are compared without letter case there, if both paths have the same drive or share.

A user is affected only with such a link. Files would be written to the folder that the link
leads to, as v0.4.0 did.

Outcome: on such a share and in such a folder, no command that changes a plan writes outside the
repository, and links that stay inside keep working.

## Acceptance

- Each case above is refused before any write, or is shown not to occur.
- A repository on a mapped drive, a `subst` drive, or a share works, also with a junction that
  stays inside it.

## Verification Notes

- Reproduce both cases with the real CLI on Windows before changing anything, for example with
  `\\localhost\<share>` and `fsutil file setCaseSensitiveInfo`.

## Implementation Notes
