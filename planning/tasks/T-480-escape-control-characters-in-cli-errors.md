---
id: T-480-escape-control-characters-in-cli-errors
title: Escape control characters in CLI errors
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-473-explain-stopped-loops-in-terminal-output
updated_at: "2026-12-24T18:19:12Z"
---

# T-480-escape-control-characters-in-cli-errors Escape control characters in CLI errors

## Description

Bug, reproduced with the real CLI while fixing T-473. A repository with a task
file named `e<ESC>]0;pwned<BEL>.md` makes `taskrail next` print
`parse task e<ESC>]0;pwned<BEL>.md: ...` to stderr with the raw bytes, so the
file name changes the terminal title. `cmd/taskrail/main.go` prints every error
as is. A loop refused before its first child takes the same path, for example
when an earlier child left such a file.

T-473 escapes only the diagnostic that `loop` prints on stdout.

Outcome: text from a repository cannot control the terminal through a CLI error.

## Acceptance

- A human CLI error prints control characters from file names, paths, and file content as visible escapes.
- Error messages without control characters keep their text, including intended line breaks.
- Machine output does not change.

## Verification Notes

- CLI test with a hostile task file name for an ordinary command and a refused loop, with an ordinary multi-line error as control. `terminalSafe` in `cmd/taskrail/loop_diagnostic.go` already escapes one line.

## Implementation Notes
