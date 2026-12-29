---
id: T-597-clean-up-after-a-killed-ordinary-writer
title: Clean up after a killed ordinary writer
status: todo
priority: low
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-28T13:41:37Z"
---

# T-597-clean-up-after-a-killed-ordinary-writer Clean up after a killed ordinary writer

## Description

Found at a9bd66f by the acceptance check with the real CLI. A killed ordinary writer can
leave files that nothing removes:

- `.*.repotx-*` files beside the planning files.
- A `taskrail-init-candidate-*` directory in the temporary directory after each killed `init`.

In local storage, a `.*.repotx-*` file makes `local promote` refuse with "local planning entry
.STATE.md.repotx-<n> is not a promotable durable semantic file", also after the interrupted command
was repeated. Deleting the named file helps, but the message does not say so. No other blocked
command is known. Since T-630 a leftover holds no unique work.

Outcome: leftovers of a killed ordinary writer are removed or named.

## Acceptance

- After a kill, a later command removes the files that provably belong to the killed one, or `lock status` names them.
- After a kill in local storage, `local promote` works or says what to do with the leftover file.
- Files of a running command and of the user stay.

## Verification Notes

- Real CLI: kill `task new` and `init` at each rename with `strace -e inject`.

## Implementation Notes
