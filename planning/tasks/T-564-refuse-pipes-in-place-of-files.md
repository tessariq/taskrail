---
id: T-564-refuse-pipes-in-place-of-files
title: Refuse named pipes in place of managed files
status: todo
priority: low
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-27T08:26:29Z"
---

# T-564-refuse-pipes-in-place-of-files Refuse named pipes in place of managed files

## Description

Found at e8ee27a on Linux by the acceptance check with the real CLI. A named pipe in place of a file hangs Taskrail:

- `init` and `retrofit` hang on a pipe at `.taskrail/prompts/v1/<prompt-id>.md`. Both ignore SIGTERM and need SIGKILL.
- `validate` hangs on a pipe in place of `STATE.md`, a task file, or the active spec; `status` hangs on the first two. A hung `next` keeps the mutation lock.

`prompt list` refuses such a file at once. This does not happen in normal use.

Outcome: Taskrail refuses a special file in place of a managed file instead of reading it.

## Acceptance

- Each case above refuses within a second, names the path, and leaves no lock.

## Verification Notes

- Real CLI on Linux: put a pipe at each managed path and run the commands with a timeout.

## Implementation Notes
