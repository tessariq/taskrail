---
id: T-481-print-validation-violations-in-human-output
title: Print validation violations in human output
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-473-explain-stopped-loops-in-terminal-output
updated_at: "2026-12-24T18:19:13Z"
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
