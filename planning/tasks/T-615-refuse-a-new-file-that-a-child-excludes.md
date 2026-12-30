---
id: T-615-refuse-a-new-file-that-a-child-excludes
title: Refuse a new file that a child hides with an exclude rule
status: completed
priority: high
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-30T02:12:54Z"
completion_id: "e5997916e93da82e8ae1f000e819d32f"
last_verification_id: "313bc95b277d57d44aa663e1fb981bb8"
last_verification_result: pass
last_verified_at: "2026-12-30T02:12:54Z"
last_verified_completion_id: "e5997916e93da82e8ae1f000e819d32f"
---

# T-615-refuse-a-new-file-that-a-child-excludes Refuse a new file that a child hides with an exclude rule

## Description

Bug, reproduced during T-609 at f7fb454 with that change, on Linux, with the real CLI and a
scripted child. The child of a sequential loop writes a new `helper.py`, adds a line for it to
`.git/info/exclude`, commits a `lib.py` that imports it, and completes and verifies its task.
The loop reports `completed_pass` with `git.clean: true`. A `--check` that needs `helper.py`
passes too, because it runs in the worktree. The commit does not contain the file.

A parallel batch rejects such a candidate only if its check needs the file.

An exclude rule is a common way to keep a file out of `git status`, so an ordinary agent can do
this. Agents also use it for scratch files that no commit needs, and local storage keeps its own
rules in the same file. A rule in the user's global ignore file has the same effect and was not
tested.

Outcome: a loop does not report success while its child hides a new file with an ignore rule that no commit contains.

## Acceptance

- If the child adds an uncommitted ignore rule that hides a new file, a sequential loop and a parallel worker do not report success, and the reason names the file.
- Rules and ignored files from before the child do not stop a loop, and neither does a file that a committed `.gitignore` ignores.
- Local storage and verification artifacts keep working.
- `docs/loop.md` says what a child can do with scratch files.

## Verification Notes

- Real CLI with a scripted child: the rule in `.git/info/exclude` and in the global ignore file, committed and local storage, with and without `--check`, and the control without a rule.

## Implementation Notes

- 2026-12-30T02:12:52Z: A loop compares, after each child, the ignore rules and untracked files with those from its start. If a new rule in the exclude file, in the global ignore file, or in a .gitignore that hides itself among tracked files hides a new file, a sequential loop ends in invalid_postflight, a parallel worker is not integrated, and delivery_dirty names the file. Old rules and files, committed rules, tool directories, and planning/artifacts stop nothing. docs/loop.md says where a child can keep scratch files.
- 2026-12-30T02:12:54Z: verification pass id 313bc95b277d57d44aa663e1fb981bb8 previous none completion e5997916e93da82e8ae1f000e819d32f
