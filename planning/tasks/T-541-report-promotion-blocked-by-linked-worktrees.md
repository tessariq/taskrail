---
id: T-541-report-promotion-blocked-by-linked-worktrees
title: Report promotion as blocked beside linked worktrees
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T23:08:32Z"
---

# T-541-report-promotion-blocked-by-linked-worktrees Report promotion as blocked beside linked worktrees

## Description

Bug, reproduced on Linux with the real CLI at 884713f by the review of T-533; older than
that task. In a repository with a linked worktree, `taskrail local status` reports
`promotion ready: true` and no violation, but `local promote` refuses with `local promotion
refuses a shared Git exclusion scope with linked worktrees`.

This happens in normal use: every local plan in a repository with linked worktrees is
affected, and since T-533 more than one of them can have a plan. It loses no work and does
not block the project, but the reported readiness is false, for people and for agents that
read `promotion_ready`.

Outcome: `local status` never reports a promotion as ready that `local promote` refuses
because of linked worktrees.

## Acceptance

- With a linked worktree, `promotion_ready` is false, and a violation within the machine contract names the reason. If the contract has no code that fits, ask before changing it.
- Without a linked worktree, or after the last one was removed, the result is as before.
- Local plans of other worktrees stay valid and ignored.

## Verification Notes

- Real CLI: run `local status`, with and without `--json`, and `local promote` with and without a linked worktree.

## Implementation Notes
