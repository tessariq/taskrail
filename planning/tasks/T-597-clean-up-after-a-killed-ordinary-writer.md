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

They block no command. A `.*.repotx-*` file can hold the only copy of a task after a killed
`task rename` (T-630), so never remove one whose content is nowhere else.

Outcome: leftovers of a killed ordinary writer are removed or named.

## Acceptance

- After a kill, a later command removes the files that provably belong to the killed one, or `lock status` names them.
- Files of a running command and of the user stay.

## Verification Notes

- Real CLI: kill `task new` and `init` at each rename with `strace -e inject`.

## Implementation Notes
