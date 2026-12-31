---
id: T-666-refuse-a-loop-commit-that-untracks-the-plan
title: Refuse a loop commit that untracks the plan
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-31T21:05:18Z"
---

# T-666-refuse-a-loop-commit-that-untracks-the-plan Refuse a loop commit that untracks the plan

## Description

Bug, reproduced on Linux with the real CLI at 62813b22; the acceptance check found the same at
969244d. A child runs `git rm --cached` on a plan file, adds an ignore rule for it, and commits both.
The loop counts the deleted path as part of the delivery:

- Sequential, with `STATE.md`: the loop exits 0 with `completed_pass`. A clone has no `STATE.md`, and `validate` fails there.
- Parallel, with the file of another task: the commit is published. That task disappears from the source worktree and from Git, and `validate` still reports `state valid`.

The child must untrack plan files on purpose. Git history keeps the last committed version.

Outcome: a loop refuses a commit that removes a plan file from Git.

## Acceptance

- Removing the task file, `STATE.md`, a spec, a replacement prompt, or the file of another task from Git ends the task as `invalid_postflight`, or as `integration_failed` in a parallel loop, and the report names the file.
- A task rename or other change that Taskrail commands make in a permitted way still passes.

## Verification Notes

- Real CLI: one child per file above in a sequential and a parallel loop, then `validate` in a clone. T-543 covers the same problem in `init` and `local promote`.

## Implementation Notes
