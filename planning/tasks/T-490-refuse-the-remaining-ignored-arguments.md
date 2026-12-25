---
id: T-490-refuse-the-remaining-ignored-arguments
title: Refuse the remaining ignored arguments
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#uniform-agent-machine-results
dependencies:
    - T-434-emit-machine-envelopes-for-early-argument-errors
updated_at: "2026-12-25T06:40:40Z"
---

# T-490-refuse-the-remaining-ignored-arguments Refuse the remaining ignored arguments

## Description

Bug, reproduced with the real CLI in T-434. Some argument mistakes are still
ignored or reported in the wrong form:

- `init` and `coverage` ignore extra arguments. `init sub/dir` exits 0 and
  initializes the current directory instead of refusing.
- A mistyped subcommand of `task`, `task loop`, `task dependency`, `lock`,
  `review` or `local` prints help and exits 0, for example `task lsit`. `spec`
  and `prompt` already refuse it.
- `loop --dry-run --json -- child` and `loop --json -- child` are refused as text
  only. The spec says that argument failures use the envelope once a command is
  selected.

Outcome: a script or agent that passes a wrong argument always gets a nonzero
exit, and an envelope when it asked for `--json`.

T-434 fixed unknown flags, malformed flag values, and extra arguments of `next`,
`status`, `validate` and `stats`.

## Acceptance

- `init` and `coverage` refuse extra arguments with `invalid_arguments`, and `init` then writes nothing.
- An unknown subcommand of a command group exits nonzero and names the word it did not recognize. A group without arguments still prints its help and exits 0.
- `loop --dry-run --json -- child` and `loop --json -- child` print exactly one `invalid_arguments` envelope and start no child.

## Verification Notes

- Extend the refusal tables in `cmd/taskrail` for `init`, `coverage` and both `loop` forms; compare all files before and after `init extra`.
- CLI test for one mistyped subcommand per group, with the bare group as control.

## Implementation Notes
