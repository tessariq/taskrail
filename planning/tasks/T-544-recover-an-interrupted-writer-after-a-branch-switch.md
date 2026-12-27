---
id: T-544-recover-an-interrupted-writer-after-a-branch-switch
title: Recover an interrupted writer after a branch switch
status: todo
priority: low
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-27T02:18:15Z"
---

# T-544-recover-an-interrupted-writer-after-a-branch-switch Recover an interrupted writer after a branch switch

## Description

Bug, reproduced on Linux with the real CLI while working on T-536; older than that task.
Kill a journaled writer of a local plan while it publishes, and then check out a branch with
a committed plan before the recovery. Git replaces the marker of the local plan and files
that the transaction names. Back on the old branch, `recover` refuses for good, because Git
removed those files. Writing the same bytes and mode again does not help, because recovery
also requires the original file identity. The step of `lock status`, "Fix what this names",
can then not be done. Reproduced cases:

- `local promote --apply`: `.taskrail/config.yml holds neither recorded original nor
  candidate state`.
- `init --local`, killed after all files were written: `candidate-published phase does not
  hold the complete candidate`.
- `init --with-skills --force`, when the other branch tracks the same skills: a `SKILL.md`
  holds neither recorded state.

A killed `review publish`, and a skill refresh when the other branch tracks no skills,
recover on the old branch.

This needs a killed writer and a branch switch before the recovery, so it is rare in normal
use. It loses no work: the local plan and the originals in `.git/taskrail/transactions` stay.
It blocks Taskrail in every worktree of the repository until the user moves the transaction
away by hand. It reports no false success.

Outcome: after such a switch and back, `recover` can finish, or `lock status` names steps
that work.

## Acceptance

- For each case above, on the old branch, `recover --apply` succeeds, or `lock status` prints steps after which it does.
- No byte of the local plan or the committed one is lost, and a file that a user edited is still refused.
- On the branch with the committed plan, `recover` still changes nothing.

## Verification Notes

- Real CLI: start a local plan on a branch that is older than a committed plan, kill each writer once the journal exists, check out the branch with the plan and then the old one, and follow the printed steps on both.

## Implementation Notes
