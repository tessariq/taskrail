---
id: T-476-ignore-exported-git-variables-in-parallel-loops
title: Ignore exported Git variables in parallel loops
status: todo
priority: high
spec_ref: specs/v0.5.0.md#parallel-isolated-clone-batches
dependencies: []
updated_at: "2026-12-24T11:01:49Z"
---

# T-476-ignore-exported-git-variables-in-parallel-loops Ignore exported Git variables in parallel loops

## Description

Bug, reproduced with the real CLI at 06ef564 and with T-462. With `GIT_DIR`
exported to the source repository and `--clone-depth full`, a parallel loop's
workers commit to the source branch: Git ignores the clone they run in. The run
ended as `batch_failed` with no published task, while the source branch had four
new commits and a dirty worktree. With the default clone depth, the workers fail
and the source stays unchanged. A Git hook or a wrapper script exports such
variables. Independent review of T-462 found it.

The spec keeps the operator worktree byte- and ref-identical until final
publication preflight passes (specs/v0.5.0.md#parallel-isolated-clone-batches).

Outcome: variables that point Git at a repository, such as `GIT_DIR`,
`GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_OBJECT_DIRECTORY`, and
`GIT_COMMON_DIR`, cannot redirect a parallel loop's own Git commands or its
children away from their clone.

## Acceptance

- With any such variable exported, a parallel loop either works as without it or refuses before it creates a workspace or launches a child.
- The source branch, index, and worktree change only through final publication.
- Other Git variables, such as author identity and configuration, still apply.
- A recorded decision says whether sequential loops need the same rule.

## Verification Notes

- Integration test with `GIT_DIR` exported at full clone depth that compares source refs, index, and worktree before and after.
- Cover candidate integration, where `GIT_DIR` reaches the coordinator's own Git commands.

## Implementation Notes
