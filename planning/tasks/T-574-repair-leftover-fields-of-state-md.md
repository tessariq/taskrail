---
id: T-574-repair-leftover-fields-of-state-md
title: Repair leftover fields of STATE.md
status: todo
priority: low
spec_ref: specs/v0.5.0.md#uniform-agent-machine-results
dependencies: []
updated_at: "2026-12-27T15:51:36Z"
---

# T-574-repair-leftover-fields-of-state-md Repair leftover fields of STATE.md

## Description

Bug, reproduced on Linux with the real CLI while working on T-556; older than that task.
Add `continuation_notes: [x]` to a layout 2 `STATE.md`, or set `schema_version: 3`. Then
`validate` fails with `incompatible_layout`, and `docs/commands.md` tells the user to run
`taskrail repair --apply`. That command prints `no mechanical repairs needed` and
`validation: invalid`, exits 0, and writes nothing, because it only looks for changes of the
task pointer, the status, and the rendered body. When it writes for another reason, it
does correct both fields.

It needs a `STATE.md` that was edited by hand or by another version. It loses no work and
reports no false success. It blocks the commands that refuse an invalid plan, such as
`task rename` and `loop`, until another command writes `STATE.md`.

Outcome: `repair` finds and corrects every field of `STATE.md` that Taskrail corrects when
it writes the file.

## Acceptance

- With leftover `continuation_notes` or an unknown `schema_version` as the only problem, `repair` names the change, `repair --apply` writes it, and `validate` passes.
- `repair` on a consistent `STATE.md` still writes nothing.

## Verification Notes

- Extend an existing repair test with both fields, and check that the file stays unchanged when nothing is wrong.

## Implementation Notes
