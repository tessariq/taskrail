---
id: T-599-describe-loops-and-recovery-in-linked-worktrees
title: Describe loops and recovery in linked worktrees
status: todo
priority: low
spec_ref: specs/v0.5.0.md#parallel-isolated-clone-batches
dependencies: []
updated_at: "2026-12-28T13:41:39Z"
---

# T-599-describe-loops-and-recovery-in-linked-worktrees Describe loops and recovery in linked worktrees

## Description

Found at a9bd66f by the acceptance check with the real CLI. None of these loses work:

- `loop --parallel 2` refuses to run in a linked worktree. The refusal is clear, but `loop --help` and `docs/loop.md` do not mention it.
- `init --local` is killed in a linked worktree, and that worktree is removed and added again at the same path. `lock status` then advises a `recover` that cannot work. T-528 covers the removed worktree, but not this case.

Outcome: the documentation and `lock status` describe both cases correctly.

## Acceptance

- The help text and `docs/loop.md` say where a parallel loop can run.
- For the recreated worktree, `lock status` prints a step that works or says that no command can finish the transaction.

## Verification Notes

- Real CLI: both cases in fresh repositories.

## Implementation Notes
