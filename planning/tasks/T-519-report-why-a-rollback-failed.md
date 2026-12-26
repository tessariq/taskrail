---
id: T-519-report-why-a-rollback-failed
title: Report why a rollback failed
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#uniform-agent-machine-results
dependencies: []
updated_at: "2026-12-26T07:57:10Z"
---

# T-519-report-why-a-rollback-failed Report why a rollback failed

## Description

Bug, reproduced on Linux with the real CLI while working on T-503; older than that
task. When a writer fails and its rollback fails too, the JSON error is only
`recovery_pending: repository recovery is pending`, with empty `paths` and `snapshots`.
The code `rollback_failed`, the cause, and the affected files are lost, in text output
too. The command boundary (`finishCommand` in `cmd/taskrail/machine.go`) checks for a
pending recovery after the command and replaces the error of the writer. It affects every
command that uses a durable transaction: reviewed import, `init` upgrades, workflow
publication, and `local promote`.

No data is lost and `recover` still works, because the error names the transaction. But
the user does not learn what to fix first, such as a directory without write permission,
and an agent cannot tell its own failure from an older pending recovery.

Outcome: a writer that leaves a pending recovery reports why.

## Acceptance

- A failed rollback reports the code that the machine companion assigns to it, its cause, the affected logical paths with snapshots, and the recovery reference.
- A command that finds an older pending recovery still reports `recovery_pending`.
- Text output names the cause and the `recover` command.

## Verification Notes

- Real CLI: make `planning/tasks` read-only as soon as a reviewed import has published its first task, then compare the JSON and text error with the transaction.

## Implementation Notes
