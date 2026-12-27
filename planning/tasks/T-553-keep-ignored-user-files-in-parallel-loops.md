---
id: T-553-keep-ignored-user-files-in-parallel-loops
title: Keep ignored user files in parallel loops
status: completed
priority: high
spec_ref: specs/v0.5.0.md#parallel-isolated-clone-batches
dependencies: []
updated_at: "2026-12-27T10:31:12Z"
completion_id: "1385d06f2e0b620c2d694a2b15b3030d"
last_verification_id: "c68a5aacf263405d36ca11d777537aa1"
last_verification_result: pass
last_verified_at: "2026-12-27T10:31:12Z"
last_verified_completion_id: "1385d06f2e0b620c2d694a2b15b3030d"
---

# T-553-keep-ignored-user-files-in-parallel-loops Keep ignored user files in parallel loops

## Description

Bug, reproduced twice on Linux with the real CLI at e8ee27a by the acceptance check. A local
`loop --parallel` run can replace a file of the user that Git ignores, and still report
`batch_pass` with exit 0. The old bytes are in no Git object, so they are lost.

A worker clone does not inherit `.git/info/exclude`. When a worker commits a file at the path
of an ignored user file, the publication runs `git merge --ff-only`, which overwrites ignored
files without asking. The clean-worktree check does not see them. A `.gitignore` rule has the
same effect when a worker uses `git add -f` or removes the rule, and so does an ignored
directory that a worker replaces with a file. A file that is not ignored makes the loop refuse,
as it should.

This can happen in normal use, loses work, and reports a false success.

Outcome: a parallel run never changes or removes an untracked file of the user, ignored or not.

## Acceptance

- When an integrated commit would write over an ignored file or directory, publication refuses before it changes the branch, index, or worktree. The run fails, the result names the path, and the integrated work is retained as for other refused publications.
- The user's bytes are unchanged in every such case.
- Ignored files at paths that no integrated commit touches do not affect a run.

## Verification Notes

- Real CLI with scripted children: an ignored file through `.git/info/exclude`, a tracked `.gitignore` with `git add -f`, a removed rule, and an ignored directory that becomes a file, each with a control without the user file.

## Implementation Notes

- 2026-12-27T10:31:11Z: Publication compares untracked files with the paths of the integrated commits and refuses with publish_failed before it changes the source.
- 2026-12-27T10:31:12Z: verification pass id c68a5aacf263405d36ca11d777537aa1 previous none completion 1385d06f2e0b620c2d694a2b15b3030d
