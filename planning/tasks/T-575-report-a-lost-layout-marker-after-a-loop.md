---
id: T-575-report-a-lost-layout-marker-after-a-loop
title: Report a lost layout marker after a loop
status: todo
priority: low
spec_ref: specs/v0.5.0.md#uniform-agent-machine-results
dependencies: []
updated_at: "2026-12-27T16:13:58Z"
---

# T-575-report-a-lost-layout-marker-after-a-loop Report a lost layout marker after a loop

## Description

Bug, reproduced on Linux with the real CLI while reviewing T-556; older than that task. When
the child of a `loop`, or its `--check` program, deletes `.taskrail/config.yml`, the loop
fails, but its result has `validation.valid: true`. `validate` directly afterwards fails
with `state schema_version must be 1`. The loop judges the repository by the layout that it
read at the start, and does not look at the marker again.

This does not happen in normal use, because no Taskrail command deletes the marker. It
loses no work and does not block the project. The result contains a false `valid`, although
the loop itself reports a failure and names the missing evidence.

Outcome: the validation in a loop result is what `validate` says after the loop.

## Acceptance

- After a child or a check deleted or damaged `.taskrail/config.yml`, `validation` in the result is invalid.
- Outcome, exit code, and Git observations of a loop stay as they are.

## Verification Notes

- Extend an existing loop check test with a check that deletes the marker, and compare the result with `validate`.

## Implementation Notes
