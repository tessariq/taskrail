---
id: T-637-render-the-configured-review-maximum
title: Render the configured review maximum
status: todo
priority: low
spec_ref: specs/v0.5.0.md#task-implementation-prompt
dependencies: []
updated_at: "2026-12-30T00:29:24Z"
---

# T-637-render-the-configured-review-maximum Render the configured review maximum

## Description

Found by the T-174 gate check with the real CLI at 630fe72f. `prompt render task-implementation`
always says one review round, even if the project configures two. The loop reads the setting correctly.

The packaged skills `autonomous-task` and `autonomous-backlog` also name a "configured maximum"
without saying where to read it.

Outcome: the rendered prompt names the configured review maximum, and the skills say where to read it.

## Acceptance

- With a configured maximum of one or two, `prompt render` and the loop name the same number.
- Each skill that mentions the configured maximum says how to read it.

## Verification Notes

- Real CLI: render with both settings and compare with the prompt that a loop child receives.

## Implementation Notes
