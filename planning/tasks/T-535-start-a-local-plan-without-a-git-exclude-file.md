---
id: T-535-start-a-local-plan-without-a-git-exclude-file
title: Start a local plan without a Git exclude file
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T17:21:33Z"
---

# T-535-start-a-local-plan-without-a-git-exclude-file Start a local plan without a Git exclude file

## Description

Bug, reproduced on Linux with the real CLI at 919dbc7 while working on T-508; older than
that task. If `.git/info/exclude` does not exist, `taskrail init --local` and the commands
that initialize local storage implicitly fail with `durable transaction validation at :
<path>/.git/info/exclude changed after local-init preflight`. Git creates the file from its
template, so it is missing with an empty or custom one (`git init --template=`,
`init.templateDir`), or after a user removed it.

This can happen in normal use, but is uncommon. No work is lost. Local mode cannot start,
and the message names a wrong cause. Creating an empty `.git/info/exclude` avoids it; the
directory alone does not.

Outcome: a local plan starts in a repository without a Git exclude file.

## Acceptance

- `init --local` and an implicit start succeed without `.git/info/exclude`, with and without the `.git/info` directory, and the managed paths are ignored afterwards.
- A failed start leaves no exclude file or directory behind that it created.

## Verification Notes

- Real CLI: `git init --template=`, then `init --local`, `validate`, and `git status`; repeat with an empty `.git/info`, and with `next`.

## Implementation Notes
