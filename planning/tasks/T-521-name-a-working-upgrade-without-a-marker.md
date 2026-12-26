---
id: T-521-name-a-working-upgrade-without-a-marker
title: Name a working upgrade for unmarked repositories
status: todo
priority: low
spec_ref: specs/v0.5.0.md#layout-compatibility-and-upgrade
dependencies: []
updated_at: "2026-12-26T07:57:11Z"
---

# T-521-name-a-working-upgrade-without-a-marker Name a working upgrade for unmarked repositories

## Description

Bug, reproduced on Linux with the real CLI by the review of T-503; older than that
task. In a layout 1 repository without the `.taskrail/config.yml` marker, writers and
the reviewed import refuse with `incompatible_layout` and advise
`taskrail init --apply --confirm-quiescent`. That command then fails with
`invalid_arguments`, because an unmarked repository must be adopted first. Running
`taskrail init` once and then the advised command works.

Nothing is written or lost. It affects only repositories from before the marker existed.
T-508 covers repositories without Taskrail.

Outcome: the advised commands work as printed.

## Acceptance

- Without a marker, the refusal names `taskrail init` as the first step and the upgrade as the second, and both succeed in that order.
- With a layout 1 marker, the refusal keeps its current advice.

## Verification Notes

- Real CLI: remove the marker of a layout 1 repository, run a writer, then run exactly the advised commands.

## Implementation Notes
