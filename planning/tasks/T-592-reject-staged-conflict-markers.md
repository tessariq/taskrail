---
id: T-592-reject-staged-conflict-markers
title: Reject conflict markers that a child stages
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#parallel-isolated-clone-batches
dependencies: []
updated_at: "2026-12-28T08:40:48Z"
completion_id: "b7af939368ee7a26cd0c5eca771e5b7d"
last_verification_id: "38715d0e25c503011d27070c9ed0a856"
last_verification_result: pass
last_verified_at: "2026-12-28T08:40:48Z"
last_verified_completion_id: "b7af939368ee7a26cd0c5eca771e5b7d"
---

# T-592-reject-staged-conflict-markers Reject conflict markers that a child stages

## Description

Bug, reproduced with the real CLI while working on T-586. Taskrail decides from the Git index
whether a conflict child resolved a file. `git add` clears the conflict there even if the file
still contains `<<<<<<<`, `=======`, and `>>>>>>>`. A scripted child that only ran `git add` on
the conflicted files, with a check that passes, ended as `batch_pass`, and the published files
contained the markers.

A build or test usually catches this in code, but not in documentation, configuration, or files
that no check reads. An agent that runs `git add -A` after an incomplete resolution is enough.
The user gets a false success with broken files on the branch. Since T-586 the prompt warns the
child, but Taskrail does not enforce it.

Outcome: a batch does not publish conflict markers that the replay wrote and the child left.

## Acceptance

- A candidate whose child staged a file with conflict markers of the replay is `integration_failed`, and the reason names the file.
- A file that contained such lines before the replay, for example documentation about Git, does not cause a rejection.
- Local and review delivery behave alike, and later independent candidates are still considered.

## Verification Notes

- Real CLI with scripted children: stage a file without resolving it, resolve only one of two hunks, and resolve a file whose text legitimately shows markers.

## Implementation Notes

- 2026-12-28T08:40:47Z: Before a conflict child starts, Taskrail records the marker lines that Git wrote into the conflicted files. After the rebuild it rejects a resolution that has one of them in any changed file and names the file. Lines that the candidate, its parent, or HEAD already has in a changed file do not count. docs/loop.md lists the limits.
- 2026-12-28T08:40:48Z: verification pass id 38715d0e25c503011d27070c9ed0a856 previous none completion b7af939368ee7a26cd0c5eca771e5b7d
