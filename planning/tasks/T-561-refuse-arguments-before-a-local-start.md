---
id: T-561-refuse-arguments-before-a-local-start
title: Refuse wrong arguments before a local start
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-27T08:26:26Z"
---

# T-561-refuse-arguments-before-a-local-start Refuse wrong arguments before a local start

## Description

Found at e8ee27a on Linux by the acceptance check with the real CLI. In a new repository, `task rename T-1` without `--slug` or
`--title`, with both of them, or `task repoint T-1` without a target prints
`local storage was initialized` and then refuses the arguments. The local plan stays. The spec
puts required flags and flag combinations before the first bootstrap write; `task new`,
`block`, and `start` follow it. A bad flag value, such as `verify --result zzz`, also creates
a plan; the spec does not say whether it may.

A typing mistake is enough, but nothing is lost.

Outcome: a command with refused arguments never creates a local plan.

## Acceptance

- Every command that can start a local plan checks its flags, their combinations, and their values before it writes.

## Verification Notes

- Real CLI: run each starting command with missing, conflicting, and invalid flags in a new repository and check that no `.taskrail` exists.

## Implementation Notes
