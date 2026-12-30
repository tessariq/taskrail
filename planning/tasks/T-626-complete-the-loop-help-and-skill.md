---
id: T-626-complete-the-loop-help-and-skill
title: Complete the loop help and skill
status: completed
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-30T01:03:13Z"
completion_id: "88b42326e958048d4d08656dd89a56c5"
last_verification_id: "73850818b407c474f8169f83b6b7f5ac"
last_verification_result: pass
last_verified_at: "2026-12-30T01:03:13Z"
last_verified_completion_id: "88b42326e958048d4d08656dd89a56c5"
---

# T-626-complete-the-loop-help-and-skill Complete the loop help and skill

## Description

Two gaps in `taskrail loop --help` and the packaged `taskrail-loop` skill, found by T-437 and T-436:

- The v0.5.0 spec, `README.md`, and `docs/loop.md` call `--parallel` above one and `--delivery review` experimental in v0.5. The help and the skill do not.
- The help shows no default for `--max-review-rounds` (the config value) and `--workspace-root` (the temporary directory of the system). It does not say that Windows always refuses `--workspace-root`.

Outcome: a user who reads only the help or the skill learns the same as from `docs/loop.md`.

## Acceptance

- The help states the label, both defaults, and the Windows limit.
- The skill tells the operator about the label before it asks for a parallel width or review delivery.

## Verification Notes

- Compare the help and the skill with the flag tables in `docs/loop.md`.

## Implementation Notes

- 2026-12-30T01:03:12Z: The loop help and the packaged taskrail-loop skill now state the experimental label, the defaults of --max-review-rounds and --workspace-root, the Windows refusal, and the limits from the flag tables in docs/loop.md that affect a choice. The skill no longer says that omitting --max-review-rounds always means one round.
- 2026-12-30T01:03:13Z: verification pass id 73850818b407c474f8169f83b6b7f5ac previous none completion 88b42326e958048d4d08656dd89a56c5
