---
id: T-533-start-a-local-plan-beside-a-leftover-exclusion
title: Start a local plan beside a leftover exclusion
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T23:36:51Z"
completion_id: "b3e236a46ffd83fc8b92c1d04db0a9eb"
last_verification_id: "5e2438992dff79008b266db02876f0a6"
last_verification_result: pass
last_verified_at: "2026-12-26T23:36:51Z"
last_verified_completion_id: "b3e236a46ffd83fc8b92c1d04db0a9eb"
---

# T-533-start-a-local-plan-beside-a-leftover-exclusion Start a local plan beside a leftover exclusion

## Description

Bug, reproduced on Linux with the real CLI at 919dbc7 while working on T-508; older than
that task. `taskrail init --local` adds a block to `.git/info/exclude`, which all linked
worktrees share. A second `init --local` refuses with `Git exclusion already contains a
Taskrail local-storage entry` in two cases:

- another linked worktree of the same repository already has a local plan;
- the local plan of this worktree was deleted, for example with `git clean -fdx`.

The commands that initialize local storage implicitly, such as `next`, refuse the same
way, and no message names a next step. Read-only commands report a missing
`planning/STATE.md`, because T-508 gives no advice to run `init` that would fail.

This happens in normal use. Nothing is lost by the refusal, but local mode cannot start
in that worktree. Removing the block by hand would expose the plan of the other worktree
to Git.

Outcome: a worktree without a plan can start one although the exclusion is already there.

## Acceptance

- With an unchanged Taskrail block in the exclude file, `init --local` and an implicit start succeed in a linked worktree and after the local plan was deleted. They add no second block and leave the plans of other worktrees unchanged.
- An entry that Taskrail did not write, or a changed block, is still refused, and the message names the file.
- Read-only commands in such a worktree name the working next step, and never call a deleted plan a new repository without saying that a plan was there.

## Verification Notes

- Real CLI: two linked worktrees with one local plan each, and one worktree after `git clean -fdx`; check `validate`, `git status`, and the exclude file in each.

## Implementation Notes

- 2026-12-26T23:36:50Z: init --local and implicit starts reuse Taskrail's own block in the Git exclude file, only read it when it already covers a plan, and extend one that promotion narrowed. Foreign or changed entries, and new rules that would hide uncommitted files of another worktree, are refused. Read-only commands and the local_initialized warning say that there was another plan.
- 2026-12-26T23:36:51Z: verification pass id 5e2438992dff79008b266db02876f0a6 previous none completion b3e236a46ffd83fc8b92c1d04db0a9eb
