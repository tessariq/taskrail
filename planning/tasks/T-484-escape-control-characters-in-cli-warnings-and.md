---
id: T-484-escape-control-characters-in-cli-warnings-and
title: Escape control characters in CLI warnings and reports
status: todo
priority: low
spec_ref: specs/v0.6.0.md#human-cli-output
dependencies:
    - T-473-explain-stopped-loops-in-terminal-output
updated_at: "2026-12-25T00:20:51Z"
---

# T-484-escape-control-characters-in-cli-warnings-and Escape control characters in CLI warnings and reports

## Description

Bug, reproduced with the real CLI in the review of T-481. Human output other than
errors can print repository text raw:

- Every command prints the skill version-skew warning to stderr with the
  `taskrail_version` value from an installed skill. The value
  `"v99.0.0\e[2J\nfake line"` clears the screen and adds a line.
- `taskrail status` prints the title of the next task. The title
  `"One\e[2J\nstate valid"` clears the screen and fakes a line.

T-480 covers only errors. `loop` and `validate` already escape their reports.
Other reports were not checked.

Outcome: text from a repository cannot control the terminal through a CLI warning
or a human report.

The v0.6.0 section names only CLI errors. Extending it to warnings and reports
needs maintainer approval before this task starts.

## Acceptance

- Human warnings and reports print control characters from repository text as visible escapes, and such text cannot add a line.
- Output without control characters does not change.
- Commands that print exact content, such as `task show`, and machine output do not change.

## Verification Notes

- CLI tests with a hostile `taskrail_version` and a hostile task title, and ordinary values as control. List every human report that prints repository text and check each one. `terminalSafe` in `cmd/taskrail/loop_diagnostic.go` already escapes one line.

## Implementation Notes
