---
id: T-493-check-every-verification-report-against-its-task
title: Check every verification report against its task note
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#canonical-transition-order
dependencies:
    - T-491-keep-the-source-valid-when-an-old-verification
updated_at: "2026-12-25T12:00:41Z"
---

# T-493-check-every-verification-report-against-its-task Check every verification report against its task note

## Description

Bug, reproduced on Linux while reviewing T-491; older than that task. When a task
was verified more than once, `validate` compares only the latest report with the
task. A report of an earlier verification can state another result, time, or
predecessor than its own line in Implementation Notes, and `validate` still
passes. The same difference in the latest report is a violation.

With the latest report missing, `validate` failed before T-491, but only because
that report was missing. It never noticed the difference. Now it passes there too.

A pass that a completed audit fail follows is the exception: its completion
binding is checked.

Two related gaps, found by review of ff89f59, also let `validate` pass over damaged reports:

- The verify directory or the artifacts directory is a dangling link, or on Windows probably a plain file (from code reading). It reads as "no reports".
- A file or a dangling link replaces the directory of a single report. It is skipped.

Outcome: a present report never disagrees with the task note of the same
verification without `validate` saying so.

## Acceptance

- After two verifications of one task, changing the result, time, predecessor, or completion binding in the first report makes `validate` fail and name that report.
- The same holds when the latest report is missing.
- Damage in place of the artifacts directory, the verify directory, or one report directory makes `validate` fail and names the path. A missing directory stays valid.
- A missing report, and a report of the same task without a note, stay valid.
- Histories that the real commands write stay valid with any subset of their reports, including tasks whose notes older Taskrail versions wrote.

## Verification Notes

- Table test over the changed fields, with the latest report present and missing.
- Run `validate` with the real CLI on a task with two verifications before and after the fix.

## Implementation Notes
