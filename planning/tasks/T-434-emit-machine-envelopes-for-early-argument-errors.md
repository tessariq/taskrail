---
id: T-434-emit-machine-envelopes-for-early-argument-errors
title: Emit machine envelopes for early argument errors
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#uniform-agent-machine-results
dependencies: []
updated_at: "2026-12-25T06:40:44Z"
completion_id: "23ada5b58c6b6ece4f1e5c2979bc57d9"
last_verification_id: "40fc304b0532b33001714d24794a366d"
last_verification_result: pass
last_verified_at: "2026-12-25T06:40:44Z"
last_verified_completion_id: "23ada5b58c6b6ece4f1e5c2979bc57d9"
---

# T-434-emit-machine-envelopes-for-early-argument-errors Emit machine envelopes for early argument errors

## Description

Bug. An unknown flag placed before `--json` prints plain text to stderr and
nothing on stdout (`task loop allow T-001-x --reason r --bogus --json`), because
cobra stops parsing at the unknown flag and `machineJSONRequested`
(cmd/taskrail/machine.go) never sees `--json`. The spec says that once a
command is selected, argument failures use the envelope. In addition `next`,
`status`, `validate` and `stats` accept extra positional arguments silently;
`next --json extra` exits 0 and writes STATE.md. Found in the 2026-10-31 critical review of the loop family at 5672a13.

## Acceptance

- An unknown flag before `--json` yields exactly one `invalid_arguments` envelope on stdout.
- `next`, `status`, `validate` and `stats` reject extra positional arguments with `invalid_arguments`, and `next` writes nothing in that case.

## Verification Notes

- Smoke tests in cmd/taskrail for both cases.

## Implementation Notes

- 2026-12-25T06:40:43Z: A rejected flag now publishes one invalid_arguments envelope wherever a valid --json appears among the command's flags. next, status, validate and stats refuse extra arguments. Remaining ignored arguments are filed as T-490-refuse-the-remaining-ignored-arguments.
- 2026-12-25T06:40:44Z: verification pass id 40fc304b0532b33001714d24794a366d previous none completion 23ada5b58c6b6ece4f1e5c2979bc57d9
