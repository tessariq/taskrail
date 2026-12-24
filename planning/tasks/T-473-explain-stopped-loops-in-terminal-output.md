---
id: T-473-explain-stopped-loops-in-terminal-output
title: Explain stopped loops in terminal output
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-24T18:19:28Z"
completion_id: "187d88b527be6e3e411f7a42b513c4ba"
last_verification_id: "ecebc6ba0ccde47b3e08c7853790d10a"
last_verification_result: pass
last_verified_at: "2026-12-24T18:19:28Z"
last_verified_completion_id: "187d88b527be6e3e411f7a42b513c4ba"
---

# T-473-explain-stopped-loops-in-terminal-output Explain stopped loops in terminal output

## Description

Bug, reproduced at f7a6713 by the loop safety QA. Terminal output of a stopped
loop is only `outcome:batch_failed iterations:0` and
`loop stopped after batch_failed`. It does not name the rejected task, the
failed check, the violations, the next action, or a retained workspace. After a
conflict child leaves an escaped process, the operator is not told that a
process may still be writing. If publishing the result file fails, even the
outcome is lost: the only output is `publish result file: file already exists`.

The spec requires post-child human diagnostics to report the terminal outcome,
validation, mutation and process violations, and safe next action, among other
fields (specs/v0.5.0.md#cross-platform-autonomous-loop). `renderLoopDiagnostic`
in `cmd/taskrail/loop.go` prints only the outcome, task, and iteration count.

Outcome: an operator without a result file can see why a loop stopped, what it
left behind, and what to do next.

## Acceptance

- Human output of sequential and parallel runs reports the fields the spec lists for post-child human diagnostics.
- A failed or partial batch names each unpublished task with its reasons, the batch reasons, and every retained workspace path.
- When result-file publication fails after a child ran, the human diagnostics are still printed and the exit code and error code stay `result_file_publish_failed`.
- Machine output and the result-file format do not change.

## Verification Notes

- CLI tests for a failed check, a rejected candidate, a possibly remaining process, and an occupied result file, plus a successful run as control.

## Implementation Notes

- 2026-12-24T18:19:27Z: loop prints the full post-child diagnostic on stdout, with and without a result file and also when publishing it fails. High-tier review: 7 lanes, 2 challenges, all required findings fixed. Follow-ups: T-480, T-481.
- 2026-12-24T18:19:28Z: verification pass id ecebc6ba0ccde47b3e08c7853790d10a previous none completion 187d88b527be6e3e411f7a42b513c4ba
