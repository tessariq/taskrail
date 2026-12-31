---
id: T-647-accept-manual-test-evidence-in-a-loop
title: Accept manual-test evidence in a loop
status: completed
priority: high
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-31T20:14:35Z"
completion_id: "41cce5c21a51ca6e38f3bcc7dee0af1c"
last_verification_id: "2ac26dcf7d44f5c5e63d24e3aa010fd8"
last_verification_result: pass
last_verified_at: "2026-12-31T20:14:35Z"
last_verified_completion_id: "41cce5c21a51ca6e38f3bcc7dee0af1c"
---

# T-647-accept-manual-test-evidence-in-a-loop Accept manual-test evidence in a loop

## Description

Found by the acceptance check at 617cfb64 and reproduced twice with the real CLI on Linux. A loop
child that starts, completes, verifies and commits its task correctly, and also writes `plan.md` and
`report.md` to `<artifacts-dir>/manual-test/<task-id>/<timestamp>/`, is refused:

- Sequential, committed and local storage: `invalid_postflight` with `frozen_input_created` for both files. With committed storage the report also names `delivery_metadata_missing`, although the commit has the task file and `STATE.md`.
- Parallel: every such worker is `invalid_postflight`, and the batch publishes nothing.

The same runs without the two files pass. The packaged `autonomous-manual-test` skill names exactly
this place, and `docs/loop.md` promises that a child can keep manual-test evidence there. The
refusal is older than that sentence. The integrity check exempts only the verification directory.

Outcome: a loop accepts correct work whose child leaves manual-test evidence where the skill puts it.

## Acceptance

- New files of the selected task under the manual-test directory do not fail a sequential loop or a parallel worker, in committed and local storage and with another planning directory.
- A child that changes or deletes evidence from before the loop is still refused, and so are changes to every other frozen input.
- `delivery_metadata_missing` appears only when the commit lacks the generated metadata.
- `docs/loop.md` names exactly the places that the loop accepts.

## Verification Notes

- Real CLI with a scripted child: evidence and control, sequential in both storages and parallel; also changed and deleted old evidence, and a new file elsewhere under the artifacts directory.

## Implementation Notes

- 2026-12-31T20:14:35Z: A loop now accepts new files in the manual-test directory of the selected task, in both storages and in parallel workers. Changed or deleted older evidence and new files elsewhere stay refused. The delivery check asks the commit only for STATE.md and task files, so delivery_metadata_missing no longer appears for ignored evidence. It also copies the frozen inputs once, not once per tracked file, because evidence can now accumulate.
- 2026-12-31T20:14:35Z: verification pass id 2ac26dcf7d44f5c5e63d24e3aa010fd8 previous none completion 41cce5c21a51ca6e38f3bcc7dee0af1c
