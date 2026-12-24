---
id: T-478-stop-sequential-loops-following-git-variables
title: Stop sequential loops from following Git variables to another repository
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-24T23:27:55Z"
completion_id: "7d5920ef73c27587e9555ae859b006bc"
last_verification_id: "66ac3d2aaa46db91fed45462aeb86ccd"
last_verification_result: pass
last_verified_at: "2026-12-24T23:27:55Z"
last_verified_completion_id: "7d5920ef73c27587e9555ae859b006bc"
---

# T-478-stop-sequential-loops-following-git-variables Stop sequential loops from following Git variables to another repository

## Description

Bug, reproduced with the real CLI at 063eed3 while deciding the rule for T-476.
With `GIT_DIR` and `GIT_WORK_TREE` naming another clean repository, a sequential
loop passes preflight, launches its child, and the child's `git commit` lands in
that other repository. Taskrail's own Git commands read the same wrong
repository, so its clean-worktree and branch checks say nothing about the source.
With `GIT_DIR` alone, preflight refuses an unrelated repository because the
worktree looks dirty. It accepts a clone of the source at the same commit: the
child's commit then lands in the clone and the source stays dirty, but the loop
can exit 0.

T-476 makes parallel loops drop such variables. That rule does not fit sequential
loops, whose children work in the source repository itself. Variables that name
the source, as a Git hook exports them, are correct there. A source may also need
`GIT_ALTERNATE_OBJECT_DIRECTORIES` to be readable, and the spec gives the child
the caller's environment.

Outcome: a sequential loop never launches a child, or trusts its own checks,
while exported variables direct Git to a repository other than the one Taskrail
discovered.

## Acceptance

- With variables that direct Git to another worktree, Git directory, or ref store, a sequential loop refuses before it launches a child, and both repositories stay unchanged.
- A sequential loop started from a hook of the source, or with variables that name the source, works as before and passes them on.
- A source that needs `GIT_ALTERNATE_OBJECT_DIRECTORIES` still works.
- Dry run reports the same refusal.

## Verification Notes

- Integration test with `GIT_DIR` and `GIT_WORK_TREE` naming a second repository that compares both repositories before and after.
- The same with `GIT_DIR` alone naming a clone of the source at the same commit.
- Include `GIT_REFERENCE_BACKEND`, which `git rev-parse --local-env-vars` does not list (Git 2.54 and later).

## Implementation Notes

- 2026-12-24T23:27:54Z: Sequential loops and their dry runs refuse with git_state when an exported variable directs Git away from the discovered worktree, Git directory, common directory, index, object directory, or ref store. The refusal also precedes the implicit local bootstrap.
- 2026-12-24T23:27:55Z: verification pass id 66ac3d2aaa46db91fed45462aeb86ccd previous none completion 7d5920ef73c27587e9555ae859b006bc
