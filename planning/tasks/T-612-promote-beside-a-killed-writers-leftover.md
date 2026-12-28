---
id: T-612-promote-beside-a-killed-writers-leftover
title: Promote beside the leftover of a killed writer
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-28T22:25:22Z"
---

# T-612-promote-beside-a-killed-writers-leftover Promote beside the leftover of a killed writer

## Description

Bug, found at 2aef0cb by the QA campaign with the real CLI. T-597 says that the
`.<name>.repotx-*` file of a killed ordinary writer blocks no command. In local storage it can:

- Beside a task file, `local promote` refuses. It names the file but no step.
- In `specs/`, `local promote` moves it into the visible tree.

Deleting the file helps. It needs a kill at the wrong moment: 1 of 250 and 5 of 120 random
kills left such a file.

Outcome: a leftover temporary file neither blocks a promotion nor is promoted.

## Acceptance

- `local promote` ignores or removes a leftover that provably belongs to a killed writer, or names the step that helps.
- A file of the user with a similar name is kept.

## Verification Notes

- Real CLI: kill `task new` in local storage at its rename, follow `lock status`, and promote.

## Implementation Notes
