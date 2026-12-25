---
id: T-481-print-validation-violations-in-human-output
title: Print validation violations in human output
status: completed
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-473-explain-stopped-loops-in-terminal-output
updated_at: "2026-12-25T00:28:18Z"
completion_id: "da9486b29940493f3edc754e234e8547"
last_verification_id: "5bd335fa63a17482a0919b96b8399675"
last_verification_result: pass
last_verified_at: "2026-12-25T00:28:18Z"
last_verified_completion_id: "da9486b29940493f3edc754e234e8547"
---

# T-481-print-validation-violations-in-human-output Print validation violations in human output

## Description

Bug, reproduced with the real CLI in the review of T-473. When a repository is
invalid, for example because a task has the status `finished`, `taskrail
validate` prints only `state invalid`. The reasons appear only with `--json`.
An operator who follows a stopped loop's advice to inspect the repository or a
retained workspace therefore learns nothing from the obvious command.

Outcome: human `validate` output names every violation it found.

## Acceptance

- `taskrail validate` on an invalid repository prints each violation that `--json` reports and still exits non-zero.
- Output for a valid repository and the machine output do not change.

## Verification Notes

- CLI test with two violations that compares the human output with the `--json` list, and a valid repository as control.

## Implementation Notes

- 2026-12-25T00:28:17Z: Human validate output lists every violation under 'state invalid', in --json order, one per line, with unprintable characters escaped by terminalSafe. Machine output, valid output, stderr, and exit codes are unchanged. T-484 covers other human output that prints repository text raw.
- 2026-12-25T00:28:18Z: verification pass id 5bd335fa63a17482a0919b96b8399675 previous none completion da9486b29940493f3edc754e234e8547
