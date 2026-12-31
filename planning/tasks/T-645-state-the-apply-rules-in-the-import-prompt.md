---
id: T-645-state-the-apply-rules-in-the-import-prompt
title: State the apply rules in the import prompt
status: todo
priority: low
spec_ref: specs/v0.5.0.md#goals
dependencies: []
updated_at: "2026-12-31T18:46:25Z"
---

# T-645-state-the-apply-rules-in-the-import-prompt State the apply rules in the import prompt

## Description

Found during T-635 at a84c93bd. The prompt that `import --emit-prompt` prints lists `spec_ref`
without saying that apply requires it, while it marks other fields as required. It also does not
tell the agent to run `validate` after the apply, which `import --help` and
`docs/import-contract.md` do. A comment in `import_prompt.go` still announces an `--llm` adapter that
the product excludes.

An agent that leaves out `spec_ref` gets a clear refusal, and nothing is written.

Outcome: the emitted prompt states the same rules as the documentation.

## Acceptance

- The prompt says that each task needs a `spec_ref` before apply, and names `validate` as the step after it.
- No text or comment announces a model adapter.

## Verification Notes

- Real CLI: print the prompt for each target, and compare its field rules with what `import --apply` accepts and refuses.

## Implementation Notes
