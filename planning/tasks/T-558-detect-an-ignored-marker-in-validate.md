---
id: T-558-detect-an-ignored-marker-in-validate
title: Detect an ignored plan marker in validate
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-27T08:26:23Z"
---

# T-558-detect-an-ignored-marker-in-validate Detect an ignored plan marker in validate

## Description

Bug, reproduced twice on Linux with the real CLI at e8ee27a by the acceptance check. A commit can
silently lack `.taskrail/config.yml` while `validate` reports `state valid`:

1. Commit a plan in one worktree.
2. Start a local plan in a linked worktree. The shared exclude block now covers the marker.
3. Undo the commit with `git reset HEAD~1`, then run `git add -A` and commit again.

Git now ignores the untracked marker, so the new commit does not contain it. A clone fails with
`state schema_version must be 1`. T-534 checks for this only at `init` and at a local start.

It can happen when someone redoes a commit. It is a false success, because the user learns only
from a clone that the commit is incomplete. No bytes are lost, and
`git add -f .taskrail/config.yml` repairs it.

Outcome: `validate` does not report a committed plan as valid while Git ignores its untracked
marker.

## Acceptance

- In committed storage, when `.taskrail/config.yml` is untracked and Git ignores it, `validate` fails with a violation that names the rule, its file, and a working step. It uses a code that the machine contract already has; if none fits, ask before changing the contract.
- A tracked or staged marker, an untracked marker that Git does not ignore, local storage, and a directory without Git validate as before.
- Lifecycle commands that worked in this state still work.

## Verification Notes

- Real CLI: run the steps above, follow the printed step, clone, and run `validate` in the clone.

## Implementation Notes
