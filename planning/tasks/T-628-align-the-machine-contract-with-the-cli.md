---
id: T-628-align-the-machine-contract-with-the-cli
title: Align two passages of the machine contract with the CLI
status: todo
priority: low
spec_ref: specs/v0.5.0.md#uniform-agent-machine-results
dependencies: []
updated_at: "2026-12-29T18:51:19Z"
---

# T-628-align-the-machine-contract-with-the-cli Align two passages of the machine contract with the CLI

## Description

Two places where the v0.5.0 specs differ from the CLI. The CLI is right in both. Changing a spec contract needs the approval of a maintainer.

- Found by T-440, in `specs/contracts/v0.5.0-machine-api.md`: the staged restriction names only the missing check as coming before `unsupported`. The spec requires `--timeout` and `--result-file` for every executed review delivery, and the CLI refuses with `invalid_arguments` first. The spec also does not say that `adapter_failed` is a violation code while the outcome is `batch_failed`.
- Found by T-619: `specs/v0.5.0.md` says that init returns `skills:[]` when `--with-skills` is absent. The machine contract names the layout 2 upgrade as the exception; this passage does not.

Outcome: the specs describe both cases as the CLI behaves.

## Acceptance

- The contract gives the order of the refusals for review delivery, and says which code `adapter_failed` is.
- `specs/v0.5.0.md` names the same exception for `skills` as the machine contract.
- The CLI does not change.

## Verification Notes

- Compare the text with real JSON output of an upgrade preview and of each refusal.

## Implementation Notes
