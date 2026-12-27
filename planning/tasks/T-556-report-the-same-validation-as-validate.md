---
id: T-556-report-the-same-validation-as-validate
title: Report the same validation as the validate command
status: completed
priority: high
spec_ref: specs/v0.5.0.md#uniform-agent-machine-results
dependencies: []
updated_at: "2026-12-27T16:25:42Z"
completion_id: "4debebc7a6061d4ab71059f74d2f55b4"
last_verification_id: "f616b932b0b0d9455c90798f46072ffc"
last_verification_result: pass
last_verified_at: "2026-12-27T16:25:42Z"
last_verified_completion_id: "4debebc7a6061d4ab71059f74d2f55b4"
---

# T-556-report-the-same-validation-as-validate Report the same validation as the validate command

## Description

Bug, reproduced twice on Linux with the real CLI at e8ee27a by the acceptance check. Writers and
`repair` report a valid repository that `taskrail validate` rejects:

- After the file of the last verified task was deleted, `repair --apply` prints `validation: valid` and exits 0. `validate` then fails with `state verification tuple must match the task latest verification tuple`.
- After a `report.json` of a verification was damaged, `start`, `complete`, `repair`, and `spec activate` report valid, while `validate` fails with `verification_evidence_invalid`.

`validate` checks the verification evidence and the writers do not: they report the result of
`validateInMemory` instead of `validateLedger`. T-494 fixed this for `task rename` only.

This can happen in normal use and is a false success. It loses no work.

Outcome: the validation that a command reports equals what `taskrail validate` says directly
afterwards.

## Acceptance

- For every command whose result contains `validation`, with and without `--json`, it has the same verdict and violations as `validate` run directly afterwards.
- Violations that existed before still do not stop a command that was allowed before, and exit codes stay as they are.
- `repair` does not call the repository valid while `validate` rejects it.
- T-524 covers the differing `schema_version` case after `repair`; it may stay there.

## Verification Notes

- Real CLI in both storage modes: cause each damage, run every command that reports `validation`, and compare with `validate --json`.

## Implementation Notes

- 2026-12-27T16:25:42Z: Every result reports the validation that validate gives directly afterwards. Old evidence damage never blocks a command that worked before. T-574 and T-575 hold the remaining old gaps.
- 2026-12-27T16:25:42Z: verification pass id f616b932b0b0d9455c90798f46072ffc previous none completion 4debebc7a6061d4ab71059f74d2f55b4
