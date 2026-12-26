---
id: T-542-start-a-local-plan-in-a-nested-worktree
title: Start a local plan in a worktree nested in another one
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T23:25:02Z"
---

# T-542-start-a-local-plan-in-a-nested-worktree Start a local plan in a worktree nested in another one

## Description

Bug, reproduced on Linux with the real CLI at 884713f by the review of T-533; older than
that task. Agent tools often put linked worktrees inside the main one, for example in
`.claude/worktrees/<name>` or `.worktrees/<name>`. If the main worktree has a local plan,
or a committed plan that the branch of the nested worktree does not have, every command in
the nested worktree, `init --local` and `next` included, refuses with `managed root <main>
does not match Git worktree root <nested>`. The search for the marker walks up past the
worktree's own `.git`. No message names a next step.

This happens in normal use. It loses no work and reports no false success, but it blocks
Taskrail in the nested worktree. A worktree outside the main one works. The check behind
the refusal must stay: it keeps a command in a nested repository from using the plan of the
outer one. The existing test covers only a marker below the worktree root.

Outcome: a nested worktree without a plan can start its own local plan, or the refusal
names a step that works.

## Acceptance

- In a linked worktree inside one with a plan, `init --local` and an implicit start succeed, or the refusal names a step that works.
- A command in a nested worktree or repository never reads or writes the plan of the outer one.
- A nested worktree that has its own plan behaves as before.

## Verification Notes

- Real CLI: start a local plan, add a worktree in `.claude/worktrees/x`, then run `status`, `next`, `init --local`, and `validate` in both. Repeat with a promoted and committed plan and an older branch.

## Implementation Notes
