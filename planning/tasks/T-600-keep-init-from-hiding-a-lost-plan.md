---
id: T-600-keep-init-from-hiding-a-lost-plan
title: Keep init from hiding a lost plan
status: todo
priority: low
spec_ref: specs/v0.5.0.md#layout-compatibility-and-upgrade
dependencies: []
updated_at: "2026-12-28T14:56:04Z"
---

# T-600-keep-init-from-hiding-a-lost-plan Keep init from hiding a lost plan

## Description

Bug, reproduced on Linux with the real CLI while reviewing T-594; older than that task.
`taskrail init` succeeds in two cases in which a plan lost a file, and the plan then looks
empty or reset:

- `STATE.md` is gone beside task files, and the marker is there: `init` creates a starter
  `STATE.md`. The active spec falls back to `v0.1.0`. A layout 1 marker with
  `init --with-skills` does the same.
- `.taskrail/config.yml` is gone and named both a custom `specs_dir` and a custom
  `planning_dir`: `init` creates a second, empty plan in `specs/` and `planning/`.

No existing file changes, and Git shows what happened. Restoring the lost file from Git
repairs both.

Outcome: `init` names a lost plan file instead of starting over beside the plan.

## Acceptance

- With tasks but no `STATE.md`, `init` on a marked project refuses before any write and names the file and a step that works.
- If Git tracks a `.taskrail/config.yml` that is missing in the worktree, `init` refuses before any write and names how to restore it.
- A project without tasks, and one that removed Taskrail in a commit, can still be initialized.

## Verification Notes

- Real CLI: delete each file in a committed project with a task and custom directories, run `init`, then the printed step, then `validate` and `status`.

## Implementation Notes
