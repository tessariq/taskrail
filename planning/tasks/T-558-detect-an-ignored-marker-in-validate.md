---
id: T-558-detect-an-ignored-marker-in-validate
title: Detect an ignored plan marker in validate
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-27T19:45:39Z"
completion_id: "ac80e12b40d064f7cdeee10f3bfd7172"
last_verification_id: "f6def06d99bf7770fd056ac8da135368"
last_verification_result: pass
last_verified_at: "2026-12-27T19:45:39Z"
last_verified_completion_id: "ac80e12b40d064f7cdeee10f3bfd7172"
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

- 2026-12-27T19:45:38Z: validate, task loop list, and every validation in a result report repository_invalid while Git ignores the untracked marker of a committed plan, with the rule and the git add -f to run. Only loop refuses because of it; writers, promotion, and recovery decide by the plan alone. A parallel candidate export is not judged by personal ignore rules. Filed T-577.
- 2026-12-27T19:45:39Z: verification pass id f6def06d99bf7770fd056ac8da135368 previous none completion ac80e12b40d064f7cdeee10f3bfd7172
