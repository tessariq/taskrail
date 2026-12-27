---
id: T-552-check-worktrees-whose-path-has-a-line-break
title: Check worktrees whose path has a line break
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-27T06:10:19Z"
---

# T-552-check-worktrees-whose-path-has-a-line-break Check worktrees whose path has a line break

## Description

Bug, reproduced on Linux with the real CLI in the review of T-545. A start of a local plan is
refused while its rules would hide uncommitted Taskrail files of another worktree (T-534). The
check in `internal/taskrail/local_exclude.go` reads `git worktree list --porcelain` line by
line. Git does not quote a line break in a path there, so for a worktree such as `x<newline>y`
the check looks at the wrong directory and finds nothing. The start succeeds, and Git then
ignores the uncommitted `.taskrail/config.yml` in that worktree.

This is very rare in normal use, because the path of a worktree has to contain a line break. It
deletes nothing and does not block the project. The start is a false success for the other
worktree: `git add -A` there leaves the marker out of the commit, and a clone lacks it.

Outcome: the check reads the path of every worktree correctly.

## Acceptance

- With an uncommitted committed-plan marker in a worktree whose path has a line break, a local start is refused with `path_blocked`, and the message names the file.
- The check still works with every Git version that Taskrail supports, also one without `git worktree list -z`.

## Verification Notes

- Extend the T-534 test in `internal/taskrail`, except on Windows, where such a name is not allowed.

## Implementation Notes
