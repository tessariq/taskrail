---
id: T-534-refuse-a-committed-init-with-an-ignored-marker
title: Refuse a committed init whose marker Git ignores
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T16:30:52Z"
---

# T-534-refuse-a-committed-init-with-an-ignored-marker Refuse a committed init whose marker Git ignores

## Description

Bug, reproduced on Linux with the real CLI at 919dbc7 while working on T-508; older than
that task. When `.git/info/exclude` still has the block of a local plan, from another
linked worktree or a deleted plan, plain `taskrail init` succeeds and `validate` passes.
Git ignores the new `.taskrail/config.yml`, though, so `git add -A` commits the planning
files without the marker. In a clone, `validate` then fails with `state schema_version
must be 1`, and most writers refuse with `mixed committed/local Taskrail state`.

The other order has the same effect: `init --local` in one linked worktree hides the
marker of a committed `init` in another one that is not committed yet.

This happens in normal use and is a false success: the user learns only from a clone that
the commit is incomplete. No bytes are lost, and `git add -f .taskrail/config.yml`
repairs it.

Outcome: a committed init never reports success while Git ignores its marker.

## Acceptance

- When Git ignores `.taskrail/config.yml`, `taskrail init` in committed storage, with or without `--apply`, and `retrofit --apply` refuse before the first write and name the rule and its file, or they produce a marker that Git can track.
- `init --local` in one worktree does not make Git ignore a marker that a committed `init` in another linked worktree has written but not committed; it refuses or keeps that marker visible.
- A plan of another linked worktree stays ignored.
- Without such a rule, `init` behaves as before.

## Verification Notes

- Real CLI: run `init` beside a linked worktree with a local plan and after a deleted plan, commit with `git add -A`, clone, and run `validate` in the clone.

## Implementation Notes
