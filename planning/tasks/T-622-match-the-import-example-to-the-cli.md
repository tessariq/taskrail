---
id: T-622-match-the-import-example-to-the-cli
title: Match the import example to the CLI
status: todo
priority: low
spec_ref: specs/v0.5.0.md#goals
dependencies: []
updated_at: "2026-12-29T02:50:28Z"
---

# T-622-match-the-import-example-to-the-cli Match the import example to the CLI

## Description

Found at a7a0db4 by the second QA round. `docs/import-contract.md` calls `spec_ref` optional in a
task draft, and the second task of its example has none. `import --apply` refuses such a draft with
`task spec_ref must not be empty` and writes nothing. The unedited output of `import --to tasks`
fails the same way, according to the tester.

Outcome: the documented example and the documented field rules match what `import --apply` accepts.

## Acceptance

- The example applies after only the changes that the text names, or it carries a `spec_ref` for every task.
- The field table says when `spec_ref` is needed.

## Verification Notes

- Real CLI: apply the example in a new project, with and without `spec_ref` in the second task.

## Implementation Notes
