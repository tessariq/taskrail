---
id: T-638-close-gaps-in-the-machine-output
title: Close three gaps in the machine output
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#uniform-agent-machine-results
dependencies: []
updated_at: "2026-12-30T00:29:25Z"
---

# T-638-close-gaps-in-the-machine-output Close three gaps in the machine output

## Description

Found by the T-174 gate check at 630fe72f. The machine output differs from the specs in three places:

- `review publish --type task --json` prints no JSON for an unknown task.
- The preview of a parallel loop returns `prompt: null`, also with an authorized replacement prompt. The v0.5.0 spec now states this limit.
- `lock status` and `local status` return absolute paths that the contract does not list. This one was only read, not reproduced.

Outcome: these results match the machine contract, or the maintainer approves a change of the contract.

## Acceptance

- An unknown task gives an envelope with `task_not_found`.
- The parallel preview reports the prompt policy.
- Each absolute path is listed in the contract or replaced by one that the contract allows.

## Verification Notes

- Real CLI with `--json`: each case and its successful control.

## Implementation Notes
