---
id: T-569-keep-hidden-edits-outside-a-sparse-checkout
title: Keep hidden edits outside a sparse checkout in parallel loops
status: todo
priority: low
spec_ref: specs/v0.5.0.md#parallel-isolated-clone-batches
dependencies: []
updated_at: "2026-12-27T10:23:53Z"
---

# T-569-keep-hidden-edits-outside-a-sparse-checkout Keep hidden edits outside a sparse checkout in parallel loops

## Description

Bug, reproduced on Linux with the real CLI during T-553, and older than that task. The source
is a sparse checkout with `sparse.expectFilesOutsideOfPatterns=true`, and the user has edited a
tracked file outside the sparse patterns. Git status hides that edit, so the clean check passes.
If a worker commit removes the file or turns it into a directory, the fast-forward deletes the
edited file, and the loop reports `batch_pass` with exit 0.

This needs an opt-in Git setting, so it is not normal use. When it happens, it loses work and
reports a false success.

Outcome: a local parallel run never deletes or overwrites an edit to a tracked file that Git
status hides.

## Acceptance

- With that setting and such an edit, publication refuses with `publish_failed` before it changes the branch, index, or worktree, and names the file, if a commit changes or removes the file.
- An unedited file outside the patterns, and an edited one that no commit touches, do not affect a run.

## Verification Notes

- Real CLI with scripted children: the edited file is removed, changed, and replaced by a directory, with an unedited file and an untouched path as controls.

## Implementation Notes
