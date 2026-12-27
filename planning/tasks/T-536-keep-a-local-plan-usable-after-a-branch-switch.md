---
id: T-536-keep-a-local-plan-usable-after-a-branch-switch
title: Keep a local plan usable after a branch switch
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-27T02:49:39Z"
completion_id: "2406f4ed764761ef8812abaa8e091a56"
last_verification_id: "b93c36af0f665ea2eb6625f93dc40b64"
last_verification_result: pass
last_verified_at: "2026-12-27T02:49:39Z"
last_verified_completion_id: "2406f4ed764761ef8812abaa8e091a56"
---

# T-536-keep-a-local-plan-usable-after-a-branch-switch Keep a local plan usable after a branch switch

## Description

Bug, reproduced on Linux with the real CLI by the review of T-508; older than that task.
In a clone whose main branch has a committed plan, check out a branch that is older than
the plan and start a local plan there, with `init --local` or implicitly with `next`. Git
treats the ignored `.taskrail/config.yml` as disposable, so `git checkout main` replaces it
without a warning. Every command on main then refuses with `mixed committed/local Taskrail
state at <path>/.taskrail/local`. Back on the old branch the local marker is gone, and the
commands there, `init --local` and `repair --apply` included, refuse the same way.

This happens in normal use. No task files are lost, but both plans are unusable in that
worktree, and no message names a next step. Moving `.taskrail/local` away restores main. On
the old branch, putting it back together with a copy of the local marker restores the local
plan.

Outcome: a branch switch that replaces the local marker leaves both plans usable, or the
refusal names steps that restore them.

## Acceptance

- After the switch, commands on main and on the old branch either work or name exact steps, and following these steps keeps every task of both plans.
- No printed step deletes or overwrites the local plan or the committed one.
- A real mix of both storage modes is still refused.

## Verification Notes

- Real CLI: a clone with a committed plan on main and none on an older branch; start a local plan on the older branch with one task, switch to main and back, and follow the printed steps on each branch.

## Implementation Notes

- 2026-12-27T02:49:39Z: Refusals after a branch switch or merge name guarded steps that set the local plan aside or restore it, and an empty plan can no longer replace one that was set aside.
- 2026-12-27T02:49:39Z: verification pass id b93c36af0f665ea2eb6625f93dc40b64 previous none completion 2406f4ed764761ef8812abaa8e091a56
