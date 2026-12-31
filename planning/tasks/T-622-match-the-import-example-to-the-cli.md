---
id: T-622-match-the-import-example-to-the-cli
title: Match the import example to the CLI
status: completed
priority: low
spec_ref: specs/v0.5.0.md#goals
dependencies: []
updated_at: "2026-12-31T18:46:29Z"
completion_id: "8cc510487a7be2c022613ff0a3f856a6"
last_verification_id: "f93cdcb4888c1329fdf3ec4d2b87b939"
last_verification_result: pass
last_verified_at: "2026-12-31T18:46:29Z"
last_verified_completion_id: "8cc510487a7be2c022613ff0a3f856a6"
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

- 2026-12-31T18:46:28Z: Met by the import texts of T-635; no further change was needed.
- 2026-12-31T18:46:29Z: verification pass id f93cdcb4888c1329fdf3ec4d2b87b939 previous none completion 8cc510487a7be2c022613ff0a3f856a6
