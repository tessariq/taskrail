---
id: T-518-import-with-linked-artifacts
title: Import with links in the artifacts
status: todo
priority: low
spec_ref: specs/v0.5.0.md#adversarial-spec-to-task-decomposition
dependencies: []
updated_at: "2026-12-26T07:57:10Z"
---

# T-518-import-with-linked-artifacts Import with links in the artifacts

## Description

Bug, reproduced on Linux with the real CLI while working on T-503; older than that
task. If the artifacts directory contains a symlink or a hard-linked file, for example
from `node_modules` or a local `git clone` in a manual-test sandbox, `taskrail import`
refuses a valid published decomposition in both storage modes, in preview and in apply.
The messages are `entry "node" changed while inspecting` for a symlink, although
nothing changed, and `entry is not a regular unlinked file: "a" has 2 links`. Neither
names the directory.

Nothing is written or lost, and deleting the sandbox helps, but the user cannot tell that
from the message. T-516 covers the same cause for `local promote`.

Outcome: unrelated links in the artifacts do not block an import.

## Acceptance

- Preview and apply succeed with a symlink and with a hard-linked file in the artifacts directory, in committed and in local storage.
- A link in the published decomposition, the cited spec review, the task directory, or a verification report that the import depends on still refuses, and the message names its logical path.
- Preview and apply still give the same answer.

## Verification Notes

- Real CLI in both storage modes: publish a decomposition, add each kind of link to the artifacts, then preview and apply.

## Implementation Notes
