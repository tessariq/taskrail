---
id: T-534-refuse-a-committed-init-with-an-ignored-marker
title: Refuse a committed init whose marker Git ignores
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-27T00:56:33Z"
completion_id: "00d05a4aa52e2b0bc6cc09fc6bd5ac42"
last_verification_id: "16b79803a32b62c3e9b2e60631ca9b55"
last_verification_result: pass
last_verified_at: "2026-12-27T00:56:33Z"
last_verified_completion_id: "00d05a4aa52e2b0bc6cc09fc6bd5ac42"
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

- 2026-12-27T00:56:33Z: init in committed storage, retrofit, and the layout 2 upgrade refuse, as preview and apply, while Git ignores an untracked .taskrail/config.yml, and name the rule, its file, and a step. init --local and implicit starts refuse while their new rules would hide uncommitted files of another worktree, also without an existing block. Limit: without a block, a worktree that Git cannot locate or read is not checked, because refusing would stop first local plans that work today; docs/commands.md says so. T-543 covers other plan files, skills, and local promote.
- 2026-12-27T00:56:33Z: verification pass id 16b79803a32b62c3e9b2e60631ca9b55 previous none completion 00d05a4aa52e2b0bc6cc09fc6bd5ac42
