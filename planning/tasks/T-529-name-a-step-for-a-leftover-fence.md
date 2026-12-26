---
id: T-529-name-a-step-for-a-leftover-fence
title: Name a working step for a leftover migration fence
status: todo
priority: low
spec_ref: specs/v0.5.0.md#layout-compatibility-and-upgrade
dependencies: []
updated_at: "2026-12-26T13:55:40Z"
---

# T-529-name-a-step-for-a-leftover-fence Name a working step for a leftover migration fence

## Description

Bug, seen on Linux with the real CLI during T-506; older than that task. When the
layout marker still holds a `migration_fence` but its transaction is not retained, every
command refuses with `migration_in_progress` and advises `taskrail recover <id>`. That
command then fails, because there is nothing to recover. The state was made by hand, by
deleting `.git/taskrail/transactions`. A clone of a commit that contains the fenced
marker should have it too. No kill is known to cause it.

The same message also advises to revert the upgrade through Git. That works for the
layout upgrade. It cannot work for an interrupted local promotion, because its marker is
ignored by Git and has no earlier version there. No data is lost.

Outcome: `migration_in_progress` advises only a step that works.

## Acceptance

- Without the retained transaction, the refusal for a layout upgrade names only the revert through Git.
- Without it, the refusal for a local promotion names a different step that works.
- With the retained transaction, the refusal keeps leading to `recover`.

## Verification Notes

- Real CLI: commit a fenced marker, clone the repository, and run exactly the advised step in the clone. For a promotion, kill `local promote --apply` after it wrote the fence and move the transaction and the lock away.

## Implementation Notes
