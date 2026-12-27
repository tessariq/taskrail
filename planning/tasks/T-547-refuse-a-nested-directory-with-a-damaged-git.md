---
id: T-547-refuse-a-nested-directory-with-a-damaged-git
title: Refuse a nested directory with a damaged Git directory
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies:
    - T-542-start-a-local-plan-in-a-nested-worktree
updated_at: "2026-12-27T04:06:31Z"
---

# T-547-refuse-a-nested-directory-with-a-damaged-git Refuse a nested directory with a damaged Git directory

## Description

Bug, reproduced on Linux with the real CLI by the review of T-542. Taskrail takes every
directory with a `.git` directory as the root of a Git worktree. Git itself skips a `.git`
directory without `HEAD`, `objects`, and `refs`, and uses the repository around it. In such
a directory inside a repository, `taskrail init` therefore succeeds and writes a plan there,
which `git add -A` then adds to the outer repository. `next` and `init --local` refuse with
`effective Git exclusion <path> is not the one of the shared Git directory`, and `status`
reports a missing `planning/STATE.md`. No message says that `.git` is damaged.

Before T-542, every command there refused if the outer repository had a plan. Without an
outer plan, `init` wrote the plan there before T-542 too.

This is rare in normal use: it needs an empty or incomplete `.git` directory, for example
after an interrupted copy. It loses no work, does not change the outer plan, and does not
block the project. The success of `init` is misleading, because the plan belongs to a
directory that Git does not treat as a worktree.

Outcome: Taskrail and Git agree about which directory is the worktree root, or the command
refuses and names the damaged `.git`.

## Acceptance

- In a directory whose `.git` directory Git does not accept, every command that needs a repository refuses, writes nothing, and names that `.git` directory.
- Linked worktrees, submodules, a separate Git directory, and a repository without a commit work as before.

## Verification Notes

- Real CLI: run `status`, `next`, `init --local`, and `init` in a directory with an empty `.git` directory, inside a repository with a plan and inside one without. Tests that create a bare `.git` directory as a fixture need a real one, or the entries that Git requires.

## Implementation Notes
