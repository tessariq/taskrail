---
id: T-571-name-the-failed-output-of-an-integration-child
title: Name the failed output of an integration child
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-27T11:51:58Z"
---

# T-571-name-the-failed-output-of-an-integration-child Name the failed output of an integration child

## Description

Bug, reproduced on Linux with the real CLI while working on T-554. When the output of an
aggregate child cannot be written, because stdout is a closed pipe or a full disk, a parallel
loop ends as `batch_failed` with only `integration_failed: aggregate child did not pass on
<head>`. The child evidence can even show exit code 0. `runParallelIntegrationChild` in
`internal/taskrail/loop_parallel.go` drops the stream error. By reading the code, a conflict
child loses it the same way. Workers, checks, and review adapters name it.

This can happen in normal use, as in `loop --parallel 2 ... | head -1`. It loses no work,
because the worker clones are retained by default, does not block the project, and reports no
false success. The user only gets no usable reason.

Outcome: a batch that fails because the output of an integration child could not be written
says so.

## Acceptance

- The violation for an aggregate child whose output could not be written names the write error.
- The rejection of a candidate whose conflict child could not write names it too.
- Outcomes, retained workspaces, and the reports of interrupts stay as they are.

## Verification Notes

- A test can use a failing writer for the integration child. Real CLI: a parallel run with silent workers, a chatty aggregate child, and a closed stdout.

## Implementation Notes
