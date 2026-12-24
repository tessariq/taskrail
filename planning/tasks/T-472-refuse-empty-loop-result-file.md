---
id: T-472-refuse-empty-loop-result-file
title: Refuse an empty loop result-file path
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-24T07:45:39Z"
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
