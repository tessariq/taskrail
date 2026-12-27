---
id: T-545-publish-every-start-refusal-as-json
title: Publish every start refusal as JSON
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#uniform-agent-machine-results
dependencies: []
updated_at: "2026-12-27T02:18:23Z"
---

# T-545-publish-every-start-refusal-as-json Publish every start refusal as JSON

## Description

Bug, reproduced on Linux with the real CLI at 75727ca while working on T-536. With `--json`,
some refusals print nothing on stdout. Stderr has only `command "start" publishes error
"path_blocked", which its contract does not allow`. The message with the cause and the next
step is lost. Text output is correct.

- `path_blocked`, when an implicit start is refused, for example because the project has its
  own files in `specs/`: `start`, `complete`, `block`, `unblock`, `task release`,
  `task author`, and `task loop allow|hold|clear`.
- `repository_invalid`, for every repository that cannot be read, for example with mixed
  committed and local state: `task author`.

This can happen in normal use, for agents that run a writer with `--json` in such a
repository. It loses no work and does not block the project, and the exit code is right, so it
reports no false success. The caller gets no cause and no step.

Outcome: every refusal of these commands is a valid envelope with the message of the text
output.

## Acceptance

- Each command above prints one valid error envelope for each refusal of an implicit start and of repository discovery, with the same message as in text.
- If that needs another code in a command contract, ask before changing the machine contract.
- A test fails when a command can return a discovery or start code that its contract lacks.

## Verification Notes

- Real CLI: run each command with `--json` in a repository with its own `specs/api.md` and no plan, and in one with mixed committed and local state.

## Implementation Notes
