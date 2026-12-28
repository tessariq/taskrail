---
id: T-609-refuse-edits-that-a-child-hides-from-git
title: Refuse edits that a child hides from Git
status: completed
priority: high
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-28T23:41:31Z"
completion_id: "93b64fcdc97782b3370f73c203261932"
last_verification_id: "1dbe476b5f002ef05cf788bec9c4852e"
last_verification_result: pass
last_verified_at: "2026-12-28T23:41:31Z"
last_verified_completion_id: "93b64fcdc97782b3370f73c203261932"
---

# T-609-refuse-edits-that-a-child-hides-from-git Refuse edits that a child hides from Git

## Description

Bug, reproduced at 2aef0cb on Linux with the real CLI and scripted children. The child of a
sequential loop edits a tracked file, runs `git update-index --skip-worktree` or
`--assume-unchanged` on it, commits everything else, and completes and verifies its task. The
loop exits 0 with `completed_pass` and `git.clean: true`. A `--check` passes too, because it
runs in the worktree. The same check fails on a clone of the delivered commit. Committed and
local storage behave the same. Without the flag, the loop stops with `invalid_postflight`.

The spec requires that the commit contains the complete implementation and that a delivered
outcome leaves a clean visible tree. Both flags are a common recipe for keeping a local change
out of a commit, so an ordinary agent can do this.

Users can have such flags themselves, so their presence alone is not a fault.

Outcome: a loop does not report success while its child hides an edit of a tracked file from Git.

## Acceptance

- A sequential loop ends in `invalid_postflight` if the child hides an edit of a tracked file with either flag, and the reason names the file.
- Flags that existed before the child do not stop a loop, unless the child changed the content of such a file.
- A parallel worker and an aggregate child cannot deliver a hidden edit as a success either, also when the check does not notice it.
- Sparse checkouts keep working.

## Verification Notes

- Real CLI with a scripted child: each flag, committed and local storage, with and without `--check`, and the control without a flag.

## Implementation Notes

- 2026-12-28T23:41:31Z: A loop looks at the files flagged skip-worktree or assume-unchanged before and after each child. If a file hides an edit that was not there before, or an earlier hidden edit was replaced, a sequential loop ends in invalid_postflight, a parallel worker is not integrated, and delivery_dirty names the file. Untouched flags of the user and sparse checkouts stop nothing.
- 2026-12-28T23:41:31Z: verification pass id 1dbe476b5f002ef05cf788bec9c4852e previous none completion 93b64fcdc97782b3370f73c203261932
