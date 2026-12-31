---
id: T-665-refuse-plan-paths-in-a-local-loop-commit
title: Refuse plan paths in the commit of a local loop
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-31T21:05:17Z"
---

# T-665-refuse-plan-paths-in-a-local-loop-commit Refuse plan paths in the commit of a local loop

## Description

Bug, reproduced on Linux with the real CLI at 62813b22; the acceptance check found the same at
969244d. With a local plan, a child writes a file to `planning/`, `specs/`, or `.taskrail/prompts/`
after its last Taskrail command and commits it, for example test evidence in
`planning/artifacts/manual-test/<task-id>/`. The loop exits 0 with `completed_pass` and
`"valid":true`. After that, `validate`, `status`, `next`, `repair`, and the next loop refuse with
`mixed committed/local Taskrail state`. The task ID is in the product history.

It needs an agent that uses the wrong directory at the very end. It loses no work: moving the files
out of these directories and committing that repairs the project.

Outcome: a local loop never reports success for a commit that makes the project unusable.

## Acceptance

- The task ends as `invalid_postflight`, and the report names the files and a step that works.
- Evidence in the artifacts directory of the local plan still passes.

## Verification Notes

- Real CLI: one child per directory above, with one and two iterations, and a control. T-548 covers the refusal of a local start.

## Implementation Notes
