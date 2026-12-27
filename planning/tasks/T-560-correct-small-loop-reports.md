---
id: T-560-correct-small-loop-reports
title: Correct small wrong reports of a loop
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-27T08:26:26Z"
---

# T-560-correct-small-loop-reports Correct small wrong reports of a loop

## Description

Found at e8ee27a on Linux by the acceptance check with the real CLI. Four small wrong reports of a loop:

- A failed batch without an integration clone names an `integration.workspace` that does not exist. The contract allows a path only for retained work.
- Of two loops that start at the same moment, the loser sometimes reports `repository_invalid` instead of `lock_held`, without the hint to run `lock status`. `beginLoopOwnership` returns the raw lock error.
- A change between preflight and locking is not checked again. Forced with a Git wrapper, a task that was delivered correctly ended as `invalid_postflight`.
- With both the task and the integration prompt replaced, a parallel run always refuses, whichever digest is authorized. The spec is unclear about whether the integration prompt can be replaced; decide that first.

No work is lost and no failure is reported as a success.

Outcome: these loop results name the real cause and only paths that exist.

## Acceptance

- Each case above gives the documented result, or the documentation states the limit.

## Verification Notes

- Repeat each case with scripted children. Test the lock race with two loops that start together, many times.

## Implementation Notes
