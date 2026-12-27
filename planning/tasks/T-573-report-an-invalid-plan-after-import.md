---
id: T-573-report-an-invalid-plan-after-import
title: Report an invalid plan after an import
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#adversarial-spec-to-task-decomposition
dependencies: []
updated_at: "2026-12-27T13:30:12Z"
---

# T-573-report-an-invalid-plan-after-import Report an invalid plan after an import

## Description

Bug, reproduced on Linux with the real CLI while working on T-555; older than that task.
Move or delete a spec and import a new version of it that lacks a heading which existing
tasks refer to. `import --apply` prints only `wrote spec specs/feature.md` and exits 0,
but `validate` then fails with `heading #billing not found`. With `--json` the result has
`validation.valid: false`, so only text output hides it. Apply checks the new tasks
against the new spec before it writes, but not the existing ones.

This happens in normal use, because it is the documented way to import a new version of a
spec. It loses no work. It does not block other commands, but `validate` fails until the
user repoints the tasks or restores the heading. In text output it reports a false
success. The documentation tells the user to run `validate` afterwards.

Outcome: an import that leaves the plan invalid says so.

## Acceptance

- Text output of an applied v1 import whose result is invalid names the violations and the next step.
- The JSON result and the exit code follow the machine companion, and a valid import prints the same text as before.
- An import that only leaves older, unrelated violations in place does not present them as its own.

## Verification Notes

- Real CLI in both storage modes: import a spec, add a heading and a task for it, delete the spec, import again, and compare text, JSON, exit code, and `validate`.

## Implementation Notes
