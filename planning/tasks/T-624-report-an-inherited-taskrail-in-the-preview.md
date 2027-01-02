---
id: T-624-report-an-inherited-taskrail-in-the-preview
title: Report an inherited TASKRAIL in the loop preview
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-29T18:51:15Z"
---

# T-624-report-an-inherited-taskrail-in-the-preview Report an inherited TASKRAIL in the loop preview

## Description

Found at f2176e8 by T-436, with the real CLI. With `TASKRAIL` exported, even with an empty value,
`taskrail loop --dry-run` prints `action:run` and exits 0. The same run then refuses with `loop
refuses inherited TASKRAIL`. Only `beginLoopOwnership` checks the variable, not the preflight that
preview and run share. The refusal has the code `repository_invalid`, although the repository is
fine, and does not say to unset the variable.

`docs/loop.md` describes the workaround, `env -u TASKRAIL taskrail loop ...`. Nothing is lost.

Outcome: the preview reports the refusal, and the message says what to do.

## Acceptance

- Preview and run refuse for the same reason if `TASKRAIL` is inherited, and the message says to unset it.
- The error code stays, or a maintainer approves the change to the machine contract first.
- `docs/loop.md` and the `taskrail-loop` skill, which does not mention the variable today, describe the new behavior.

## Verification Notes

- Real CLI: preview and run with `TASKRAIL` set, empty, and unset.

## Implementation Notes
