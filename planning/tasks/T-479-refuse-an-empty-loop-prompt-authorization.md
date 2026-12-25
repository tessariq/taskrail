---
id: T-479-refuse-an-empty-loop-prompt-authorization
title: Refuse an empty loop prompt authorization
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-25T00:00:03Z"
completion_id: "2f5ccf78bdf69fab483f692745ca9767"
last_verification_id: "40d9479068592dee10014d868b1e71c0"
last_verification_result: pass
last_verified_at: "2026-12-25T00:00:03Z"
last_verified_completion_id: "2f5ccf78bdf69fab483f692745ca9767"
---

# T-479-refuse-an-empty-loop-prompt-authorization Refuse an empty loop prompt authorization

## Description

Bug, reproduced with the real CLI at f7250e9 while fixing T-472. Without a
replacement prompt, `loop --allow-prompt-override-sha256 ""` runs its child and
commits, as if the flag were absent. The value `0` is refused, and
`--dry-run` with an empty value reports `action: run`. The spec says that
supplying the flag when no replacement resolves is `invalid_arguments`, so that
stale operator intent is not silently ignored.

Only built-in prompts can run this way: a replacement prompt still needs its
exact digest.

Cause: execution and dry-run detect the flag by a non-empty value, so an empty
value from an unset shell variable looks like an omitted flag.

Outcome: a supplied but empty `--allow-prompt-override-sha256` is refused before
a child starts.

## Acceptance

- An explicitly empty `--allow-prompt-override-sha256` fails with `invalid_arguments` in sequential, parallel, and dry-run invocations, with and without a replacement prompt, and no child starts.
- Omitting the flag still runs a loop with built-in prompts.

## Verification Notes

- CLI test that checks the error code and that no commit exists, with the omitted flag as control. `TestLoopRefusesEmptyResultFileBeforeAnyChild` has the fixture; extend it if that stays readable.

## Implementation Notes

- 2026-12-25T00:00:02Z: LoopPreflight refuses a supplied but empty --allow-prompt-override-sha256 with invalid_arguments, so sequential, parallel, and dry-run loops stop before any child and the refusal reaches a valid --result-file. Workers with a built-in prompt clear the digest and its set marker together. T-483 covers the other argument refusals that never reach the result file.
- 2026-12-25T00:00:03Z: verification pass id 40d9479068592dee10014d868b1e71c0 previous none completion 2f5ccf78bdf69fab483f692745ca9767
