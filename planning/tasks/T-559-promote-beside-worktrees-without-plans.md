---
id: T-559-promote-beside-worktrees-without-plans
title: Promote beside linked worktrees without plans
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-27T21:16:27Z"
completion_id: "af55c4690f97d87025cd5a862d31b021"
last_verification_id: "02af526f41dae393ed8f65b411a719bb"
last_verification_result: pass
last_verified_at: "2026-12-27T21:16:27Z"
last_verified_completion_id: "af55c4690f97d87025cd5a862d31b021"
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

- 2026-12-27T21:16:27Z: local promote refuses only while Git would show an untracked file of another worktree under the rules it removes, or while a worktree cannot be checked, and names the worktree and a step. The check runs under the repository lock; a plan that starts elsewhere during a recovery is refused by the pending recovery. local status asks the preview, which also covers T-541. Limits, stated in docs/commands.md: Git records nothing about a main worktree whose separate Git directory is named .git, or about a copied worktree directory. Filed T-578.
- 2026-12-27T21:16:27Z: verification pass id 02af526f41dae393ed8f65b411a719bb previous none completion af55c4690f97d87025cd5a862d31b021
