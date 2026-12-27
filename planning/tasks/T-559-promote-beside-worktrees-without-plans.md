---
id: T-559-promote-beside-worktrees-without-plans
title: Promote beside linked worktrees without plans
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-27T08:26:25Z"
---

# T-559-promote-beside-worktrees-without-plans Promote beside linked worktrees without plans

## Description

Found at e8ee27a on Linux by the acceptance check with the real CLI. In a repository with any linked worktree, `local promote`
refuses with `local promotion refuses a shared Git exclusion scope with linked worktrees`, even
if no other worktree has a plan. From a linked worktree it can never work, because the main
worktree always exists. The spec refuses only for an affected sibling local installation.

This is common in normal use. The plan keeps working and nothing is lost, but the user cannot
promote until every linked worktree is removed or pruned, and the message does not say so.
T-541 covers only the false `promotion_ready`.

Outcome: promotion refuses only when it would affect the local plan of another worktree.

## Acceptance

- Promotion works from the main and from a linked worktree when no other worktree has a local plan.
- With a local plan in another worktree, promotion refuses before any write, names that worktree, and leaves both plans hidden from Git.
- `local status` agrees with `local promote` about readiness.

## Verification Notes

- Real CLI: promote with linked worktrees without a plan, with a plan, and with a deleted worktree that was not pruned.

## Implementation Notes
