---
id: T-593-accept-an-aggregate-index-refresh
title: Accept an index refresh by the aggregate child
status: todo
priority: low
spec_ref: specs/v0.5.0.md#parallel-isolated-clone-batches
dependencies: []
updated_at: "2026-12-28T07:04:56Z"
---

# T-593-accept-an-aggregate-index-refresh Accept an index refresh by the aggregate child

## Description

Bug, reproduced with the real CLI while working on T-586. The aggregate child must leave the
integration clone unchanged, and Taskrail compares the bytes of the Git index for this. A plain
`git status`, `git diff`, or `git describe --dirty` rewrites the index when the timestamp of a tracked file changed, although no content
did. A scripted child that ran `touch` on a tracked file and then `git status` ended the batch as
`batch_failed` with "aggregate child changed repository inputs, Git state, or worktree content".

A formatter or generator that rewrites a file with the same content, followed by `git status`, is
enough. The finished work of the whole batch stays unpublished, and the message does not name the
cause. The worker clones are retained by default, so no work is lost. Since T-586 the prompt tells
the child how to run `git status` and `git diff` without this, but the child may not follow it,
and its tools may run Git themselves.

Outcome: an aggregate child that changed no content does not cost the batch its publication.

## Acceptance

- A refresh of the index by the aggregate child, without a change of an entry's path, mode, object, or flags, does not reject the batch.
- A staged, removed, or flagged entry still rejects it, and so does any other change that is rejected today.

## Verification Notes

- Real CLI with a scripted aggregate child: `touch` a tracked file and run each of these commands; then stage a change, and set `skip-worktree`.

## Implementation Notes
