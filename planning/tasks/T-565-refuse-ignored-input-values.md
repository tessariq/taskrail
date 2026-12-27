---
id: T-565-refuse-ignored-input-values
title: Refuse input values that are silently ignored
status: todo
priority: low
spec_ref: specs/v0.5.0.md#goals
dependencies: []
updated_at: "2026-12-27T08:26:30Z"
---

# T-565-refuse-ignored-input-values Refuse input values that are silently ignored

## Description

Found at e8ee27a on Linux by the acceptance check with the real CLI. Four small input problems:

- `coverage --min NaN` exits 0 at any coverage, although `--min` allows 0 to 100. A badly computed threshold passes a CI gate.
- `verify --followup-title` without `--create-followup` is ignored without a message, so no task is created.
- With `specs_dir: docs/specs` in a marker that was written before `init`, `init` exits 0 but `validate` fails on `active_spec_path`. `repair --apply` does not help; `spec activate` does.
- The check that refuses artifact paths in notes misses a planning directory with a space in its name.

Outcome: each input is refused or handled as documented.

## Acceptance

- `--min` refuses values that are not numbers from 0 to 100.
- A follow-up title without `--create-followup` is refused.
- `init` in a custom `specs_dir` leaves a valid repository.
- Notes that name an artifact file are refused with any planning directory.

## Verification Notes

- Real CLI: run each case with a control.

## Implementation Notes
