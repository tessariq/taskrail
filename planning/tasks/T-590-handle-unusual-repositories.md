---
id: T-590-handle-unusual-repositories
title: Handle symlinked, sparse, and foreign repositories
status: todo
priority: low
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-28T04:04:12Z"
---

# T-590-handle-unusual-repositories Handle symlinked, sparse, and foreign repositories

## Description

Found at 1335f4f on Linux by the acceptance check with the real CLI. A few unusual Git
repositories are refused or get a wrong answer:

- A `.git` that is a symlink is refused with `Git directory traversal contains symlink`. v0.4.0 worked there. A `gitdir:` file instead of the link works. The refusal is tested on purpose, but no document mentions it.
- In a sparse checkout without the plan paths, `git add -A` leaves plan files out of the commit. `git add` says so and exits 1, but `validate` reports a valid plan.
- `init` starts an empty plan over a committed one that a sparse checkout hides, and task numbers start again at T-001.
- In a repository that another user owns, a local start fails with only `exit status 128`.
- `local promote` refuses beside a worktree whose path contains a line break, and advises a path that does not exist.

No committed file is lost.

Outcome: Taskrail works in these repositories, or refuses with the cause and a step that works.

## Acceptance

- Each case above works, refuses with a correct cause and step, or is documented as a limit.
- `init` never starts a second plan over a committed one.

## Verification Notes

- Repeat each case with the real CLI, and clone after each commit.

## Implementation Notes
