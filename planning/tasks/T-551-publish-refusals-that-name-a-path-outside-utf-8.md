---
id: T-551-publish-refusals-that-name-a-path-outside-utf-8
title: Publish refusals that name a path outside UTF-8
status: todo
priority: low
spec_ref: specs/v0.5.0.md#uniform-agent-machine-results
dependencies: []
updated_at: "2026-12-27T06:10:19Z"
---

# T-551-publish-refusals-that-name-a-path-outside-utf-8 Publish refusals that name a path outside UTF-8

## Description

Bug, reproduced on Linux with the real CLI while working on T-545. When a refusal names a path
that is not valid UTF-8, `--json` prints no document, and `loop --result-file` writes no file.
An example is `next --json` while a linked worktree `w\xff` has an uncommitted
`.taskrail/config.yml`. The machine boundary rejects the message with `outcome carries text
that is not valid UTF-8`. Since T-545, stderr keeps the original message. T-524 has the same
effect for the name of a damaged task file.

This is rare in normal use: a directory name has to be outside UTF-8. It loses no work, does
not block the project, and reports no false success, because the exit code is right.

Outcome: such a refusal is an error envelope with its code and a readable form of the path.

## Acceptance

- A refusal that names a path outside UTF-8 gives one valid envelope with the code it would have otherwise, on stdout and in the result file of a loop.
- The path is shown in a form that the user can recognize, and valid text is unchanged.
- Results that carry data outside UTF-8 are still refused instead of being changed silently.

## Verification Notes

- Real CLI on Linux: the worktree above, with `next --json` and `loop --result-file`. macOS and Windows do not allow such names everywhere, so a unit test can build the message.

## Implementation Notes
