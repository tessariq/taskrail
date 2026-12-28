---
id: T-591-correct-small-planning-results
title: Correct small wrong results of planning commands
status: todo
priority: low
spec_ref: specs/v0.5.0.md#goals
dependencies: []
updated_at: "2026-12-28T04:04:13Z"
---

# T-591-correct-small-planning-results Correct small wrong results of planning commands

## Description

Found at 1335f4f on Linux by the acceptance check with the real CLI. Small wrong results of
planning commands:

- A second `local promote --apply --with-skills` after the skills were committed reports `applied: true` with empty lists instead of `unsupported`.
- Without `planning/tasks`, `validate` reports a valid state although `docs/commands.md` says `not_initialized`.
- After `git checkout --theirs planning/STATE.md`, `repair --apply` keeps the `next_action` of a blocker that no longer exists. The next `next` corrects it.
- A v1 import draft with a repeated key silently uses the last value, and invalid UTF-8 is replaced.
- `task loop allow --dry-run` creates an empty `.git/taskrail` directory.
- On layout 1, `init --with-skills --force` backs up every skill copy although only one was edited, and creates a `NOTES.md` that the upgrade then asks to merge.

None of them loses work.

Outcome: these commands report and write what the documentation says.

## Acceptance

- Each case above gives the documented result, or the documentation states the limit.

## Verification Notes

- Repeat each case with the real CLI, with `--json` where the command has it.

## Implementation Notes
