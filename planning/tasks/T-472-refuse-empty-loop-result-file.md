---
id: T-472-refuse-empty-loop-result-file
title: Refuse an empty loop result-file path
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-24T16:14:46Z"
completion_id: "c832ecd43447e8ba6907e72fdbe4f639"
last_verification_id: "361645e1398291311d89e91a477f24ad"
last_verification_result: pass
last_verified_at: "2026-12-24T16:14:46Z"
last_verified_completion_id: "c832ecd43447e8ba6907e72fdbe4f639"
---

# T-472-refuse-empty-loop-result-file Refuse an empty loop result-file path

## Description

Bug, reproduced at f7a6713 by the loop safety QA. `loop --result-file ""`, and
`--result-file=`, run as if the flag were absent, so an unset shell variable
starts unattended work that commits, writes no result file, and prints no
warning. Parallel runs and `--dry-run` behave the same; review delivery already
refuses. The spec says a malformed or empty path is `invalid_arguments`.

Cause: `cmd/taskrail/loop.go` takes the result-file path only when the value is
not empty, so the empty-path check in `PrepareLoopResultFile` is never reached.

Outcome: a supplied but empty `--result-file` is refused before anything runs.

## Acceptance

- An explicitly empty `--result-file` fails with `invalid_arguments` in sequential, parallel, and dry-run invocations, and no child starts.
- Omitting the flag still runs a loop without a result file.

## Verification Notes

- CLI test for each form, checking the exit code, the error code, that no commit exists, and the omitted-flag control.

## Implementation Notes

- 2026-12-24T16:14:45Z: loop now records whether --result-file was supplied and refuses an empty value during argument validation, as --check already does. The check runs last so review delivery keeps its own message. A path of only whitespace stays an ordinary file name, because the spec refuses only malformed or empty paths. The same gap in --allow-prompt-override-sha256 is T-479.
- 2026-12-24T16:14:46Z: verification pass id 361645e1398291311d89e91a477f24ad previous none completion c832ecd43447e8ba6907e72fdbe4f639
