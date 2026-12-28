---
id: T-598-accept-marker-like-lines-of-a-merge-driver
title: Accept marker-like lines of a merge driver
status: todo
priority: low
spec_ref: specs/v0.5.0.md#parallel-isolated-clone-batches
dependencies: []
updated_at: "2026-12-28T13:41:38Z"
---

# T-598-accept-marker-like-lines-of-a-merge-driver Accept marker-like lines of a merge driver

## Description

Bug, found at a9bd66f by the acceptance check with the real CLI. The check for staged
conflict markers treats a line that starts with one `<`, `|` or `>` and a space as a marker
if neither side of the merge had it. A custom merge driver that reformats text can write
such a line, for example a realigned Markdown table row. A correct resolution that keeps
the line is then rejected as `the conflict child staged conflict markers`.

It needs a reformatting merge driver and a conflict in the same file. The batch reports the
rejection and keeps the worker's clone, so no work is lost.

Outcome: a correct resolution passes when a merge driver wrote the matching line.

## Acceptance

- A resolution that keeps a driver's new table row or quote is accepted.
- Every marker that Git wrote is still rejected, for each conflict style and marker size.

## Verification Notes

- Real CLI: a parallel loop with a merge driver that realigns a table and leaves a conflict.

## Implementation Notes
