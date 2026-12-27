---
id: T-577-name-the-findings-when-a-loop-refuses-an-invalid
title: Name the findings when a loop refuses an invalid repository
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-27T19:37:50Z"
---

# T-577-name-the-findings-when-a-loop-refuses-an-invalid Name the findings when a loop refuses an invalid repository

## Description

Found while reviewing T-558, reproduced on Linux with the real CLI; older than that task. When
the repository is invalid, `loop` and `loop --dry-run` without `--json` print only `loop
requires a valid Taskrail repository`. They name no finding and do not point to `validate`.
With `--json`, `error.details.violations` has all of them.

This happens in normal use, whenever someone starts a loop on an invalid repository. Since
T-558 that includes a plan whose marker Git ignores, where the finding also names the step
that repairs it. It loses no work and reports no false success. It does not block the project,
because `taskrail validate` lists the findings.

Outcome: the text refusal of `loop` tells the user what is wrong or which command shows it.

## Acceptance

- On an invalid repository, the text output of `loop` and `loop --dry-run` lists the findings of `validate`, or names that command.
- The JSON error, the code `validation_failed`, and the exit code stay as they are.
- Repository text in the output cannot add lines or control characters.

## Verification Notes

- Extend an existing test of the loop refusal with the text output for one finding.
- Real CLI: start a loop on a repository with a wrong `spec_ref`.

## Implementation Notes
