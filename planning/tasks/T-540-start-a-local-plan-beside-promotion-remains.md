---
id: T-540-start-a-local-plan-beside-promotion-remains
title: Start a local plan beside the remains of a promotion
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T22:28:23Z"
---

# T-540-start-a-local-plan-beside-promotion-remains Start a local plan beside the remains of a promotion

## Description

Bug, reproduced on Linux with the real CLI while working on T-533; older than that task.
`local promote` keeps `.taskrail/local/runtime/origin.json` and the local artifacts on
disk as ignored files. After the promoted plan is committed, check out a branch that is
older than the plan in the same worktree. Git removes the marker and the committed plan,
but not the ignored remains. `init --local` and the commands that initialize local storage
implicitly, such as `next`, then refuse with `local storage root .taskrail/local already
exists`. Read-only commands report a missing `planning/STATE.md`. No message says that the
files are the remains of a promotion, or names a next step.

This can happen in normal use, but needs a promoted plan and an older branch in the same
worktree. It loses no work and reports no false success. It blocks local mode on that
branch until the user moves `.taskrail/local` away; another linked worktree is not affected.

Outcome: on such a branch a local plan can start, or the refusal names a step that works.

## Acceptance

- With only the remains of a promotion under `.taskrail/local`, `init --local` and an implicit start succeed, or the refusal and the read-only commands name exact steps that lead to a new plan.
- No artifact of the promoted plan is deleted or overwritten, and none is presented as part of the new plan.
- After a switch back, the committed plan works, or the refusal of T-536 applies.
- A `.taskrail/local` that holds specs, tasks, or a state file is still refused.

## Verification Notes

- Real CLI: start a local plan, promote it with an artifact present, commit, check out the older branch, then run `status`, `next`, and `init --local`, and follow the printed steps.

## Implementation Notes
