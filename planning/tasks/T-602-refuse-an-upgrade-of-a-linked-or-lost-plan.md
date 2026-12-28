---
id: T-602-refuse-an-upgrade-of-a-linked-or-lost-plan
title: Refuse an upgrade of a linked or lost plan
status: todo
priority: high
spec_ref: specs/v0.5.0.md#layout-compatibility-and-upgrade
dependencies: []
updated_at: "2026-12-28T17:58:41Z"
---

# T-602-refuse-an-upgrade-of-a-linked-or-lost-plan Refuse an upgrade of a linked or lost plan

## Description

Bug, reproduced at 2208663 on Linux with the real CLI and projects written by v0.4.0. The
upgrade to layout 2 reports success for two projects that it should refuse.

Linked plan files: `specs/README.md` or the active spec is a symlink, which v0.4.0 accepts.
The preview is clean and the apply exits 0, with `validation: valid` for the README and
`validation: invalid` for the spec. Then `next`, `start` and `task new` refuse with
`not_regular_file: managed path "specs/README.md" is not a regular file`. For the README,
`validate` still says valid. Older than T-594.

Lost plan: `planning/` is missing in the worktree, but Git tracks it, for example after
`rm -r planning` or in a sparse checkout. The upgrade creates an empty plan, exits 0, and
says valid. A commit of everything would then record the loss of the tasks. Before T-594 the
upgrade refused here.

Outcome: the upgrade refuses, before any write, a project that later commands cannot use or whose plan is lost.

## Acceptance

- Preview and apply refuse if a file or directory that later writers require to be regular is a link, name it, and print a step that works.
- `validate` reports such a file, so that it does not call a project valid that every writer refuses.
- Preview and apply refuse if Git tracks the plan's state or tasks that are missing in the worktree, name them, and say how to restore them.
- A project that an earlier build left with only a marker, and one that never had a committed plan, still upgrade.

## Verification Notes

- Real CLI from v0.4.0: a linked README, a linked active spec, `rm -r planning`, a sparse checkout, and a marker-only project.

## Implementation Notes
