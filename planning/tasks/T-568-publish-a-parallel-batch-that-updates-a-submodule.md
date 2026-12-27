---
id: T-568-publish-a-parallel-batch-that-updates-a-submodule
title: Publish a parallel batch that updates a submodule
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#parallel-isolated-clone-batches
dependencies: []
updated_at: "2026-12-27T10:23:53Z"
---

# T-568-publish-a-parallel-batch-that-updates-a-submodule Publish a parallel batch that updates a submodule

## Description

Bug, reproduced on Linux with the real CLI during T-553, and older than that task. A local
`loop --parallel` run fast-forwards the source to a commit that moves an initialized submodule
to another commit, or removes it. Git leaves the directory of the submodule as it is, so the
source then shows ` M sm` or `?? sm/`. The batch ends as `batch_failed` with
`publish_interrupted` and "Do not retry", although the branch has moved to the whole checked
result. The same happens when a commit removes the tracked files around a repository of the
user, which Git then shows as untracked.

This can happen in normal use of a repository with submodules. It loses no work and reports no
false success. It reports a false failure, and the next loop refuses until the user cleans up.

Outcome: a batch whose fast-forward moved the source to the checked commit does not fail only
because Git left a submodule or a repository of the user in place.

## Acceptance

- A batch that moves an initialized submodule to another commit, or removes it, does not end with `publish_interrupted`. The result shows that the source is not clean, and says what the user must do before the next loop.
- The same holds for a repository of the user that becomes visible because its surrounding tracked files are gone.
- Taskrail deletes nothing in the submodule or repository.
- A stray file or a changed tracked file after the fast-forward still gives `publish_interrupted`.

## Verification Notes

- Real CLI with scripted children: submodule moved, submodule removed, and tracked files removed around a user's repository, each with a file of the user inside, and a control with a stray file.

## Implementation Notes
