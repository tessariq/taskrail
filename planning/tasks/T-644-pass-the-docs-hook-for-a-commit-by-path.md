---
id: T-644-pass-the-docs-hook-for-a-commit-by-path
title: Pass the docs hook for a commit by path
status: todo
priority: low
spec_ref: specs/v0.5.0.md#goals
dependencies: []
updated_at: "2026-12-31T18:46:24Z"
---

# T-644-pass-the-docs-hook-for-a-commit-by-path Pass the docs hook for a commit by path

## Description

Reproduced at 617cfb64 in a fresh clone on Linux, with the lefthook hooks installed. After an edit
of `docs/loop.md`, `git commit docs/loop.md` fails in the pre-commit `docs` hook:
`TestLoopResultContractRejectsDeviations` reports `invalid object 100644 ... for
'.agents/skills/autonomous-backlog/SKILL.md'` and `Error building trees`. `git add docs/loop.md`
followed by `git commit` passes with the same edit.

For a commit with a path, Git exports a temporary index in `GIT_INDEX_FILE`. The likely cause is
that the tests inherit it and use this index in their own repositories. This is not confirmed.

Outcome: a contributor can commit a documentation change by path with the hooks installed.

## Acceptance

- `git commit <path>` with a documentation change passes the hooks when `git add` and `git commit` pass.
- A documentation change that breaks a pinned text is still refused in both forms.

## Verification Notes

- In a fresh clone with the hooks installed, commit a good and a bad documentation change in both forms.

## Implementation Notes
