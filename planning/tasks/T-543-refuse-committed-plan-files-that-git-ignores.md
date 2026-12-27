---
id: T-543-refuse-committed-plan-files-that-git-ignores
title: Refuse committed plan files that Git ignores
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T23:57:49Z"
---

# T-543-refuse-committed-plan-files-that-git-ignores Refuse committed plan files that Git ignores

## Description

Bug, reproduced on Linux with the real CLI while working on T-534; older than that task.
T-534 checks only the marker, and only in `init`, `retrofit`, and the layout 2 upgrade.
Other files of a committed plan can be hidden from Git the same way:

- With `.taskrail/` in `.gitignore`, `local promote --apply` reports success. `git add -A`
  leaves the marker out, and `validate` fails in a clone.
- With `planning/` in `.gitignore`, `init` reports success. The commit lacks the whole
  planning directory, and `validate` fails in a clone. `specs/` is open to the same problem.
- With `.claude/` in `.gitignore`, `init --with-skills` reports success, but the commit lacks
  the skills. The block of a local plan that has skills does the same in a worktree that
  already tracks its marker. `validate` passes in a clone.

This can happen in normal use, but needs a rule that covers these paths. It loses no work
and does not block the project where it happens. It is a false success: only a clone shows
that files are missing.

Outcome: no command reports a committed plan as written while Git ignores a file that the
plan needs in the commit.

## Acceptance

- `local promote`, as a preview and with `--apply`, refuses before the first write while Git ignores a marker that it does not track, and names the rule, its file, and a step that works.
- `init`, `retrofit`, the layout 2 upgrade, and `local promote` do the same for the specs and planning files they write. Preview and apply agree.
- For skills that Git ignores, the command refuses or says that a commit will lack them. Ignoring a skill directory on purpose stays possible.
- `planning/artifacts/` stays ignored, tracked files pass, and a narrowed block after a promotion does not count as a problem.

## Verification Notes

- Real CLI: for each case above, run the command, commit with `git add -A`, clone, and run `validate` in the clone. Then follow the printed step and repeat.

## Implementation Notes
