---
id: T-520-refuse-a-second-import-of-a-decomposition
title: Refuse to import a decomposition twice
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#adversarial-spec-to-task-decomposition
dependencies: []
updated_at: "2026-12-26T07:57:11Z"
---

# T-520-refuse-a-second-import-of-a-decomposition Refuse to import a decomposition twice

## Description

Gap, reproduced on Linux with the real CLI while working on T-503; older than that
task. Applying the same published decomposition twice succeeds twice. The second apply
creates every task again under new IDs, and its preview reports success with nothing
that points to the first import. The spec does not say what should happen.

An agent that retries after a lost answer, or a user who repeats the command, gets a
duplicate backlog that must be cancelled task by task. `validate` and `coverage` do not
notice, because duplicate tasks are valid.

Outcome: one published decomposition cannot create its tasks twice by accident.

This needs a decision first: Taskrail records no link from a task to the decomposition
that created it, so it cannot recognize a repeated import reliably. Options are a
record of the import, which changes a schema or the spec, or a comparison with
the exact reviewed task bodies, which stops working when a body is edited.

## Acceptance

- The spec says what a repeated import does and how it is recognized.
- After an apply, preview and apply of the same decomposition refuse without writing and name the existing tasks.
- An apply that was killed and rolled back by `recover` can be repeated.
- A different decomposition for the same spec still imports.

## Verification Notes

- Real CLI in both storage modes: apply twice, and apply again after a recovery that restored the original files.

## Implementation Notes
