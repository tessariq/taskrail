---
id: T-541-report-promotion-blocked-by-linked-worktrees
title: Report promotion as blocked beside linked worktrees
status: completed
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-28T02:16:13Z"
completion_id: "42e2f2760652860786204a7835dd441e"
last_verification_id: "cae3f6841016dac4482ebff52e3ad827"
last_verification_result: pass
last_verified_at: "2026-12-28T02:16:13Z"
last_verified_completion_id: "42e2f2760652860786204a7835dd441e"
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

T-559 changed the premise: a linked worktree without a plan no longer blocks a promotion, and
`local status` runs the same checks as `local promote`.

Outcome: `local status` never reports a promotion as ready that `local promote` refuses
because of linked worktrees.

## Acceptance

- When `local promote` refuses because of another worktree, `promotion_ready` is false and a violation names the reason. When it accepts, `promotion_ready` is true.
- Without a linked worktree, or after the last one was removed, the result is as before.
- Local plans of other worktrees stay valid and ignored.

## Verification Notes

- Real CLI: run `local status`, with and without `--json`, and `local promote` with and without a linked worktree.

## Implementation Notes

- 2026-12-28T02:16:12Z: Delivered by T-559. No further code change.
- 2026-12-28T02:16:13Z: verification pass id cae3f6841016dac4482ebff52e3ad827 previous none completion 42e2f2760652860786204a7835dd441e
