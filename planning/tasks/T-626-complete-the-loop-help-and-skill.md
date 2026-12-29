---
id: T-626-complete-the-loop-help-and-skill
title: Complete the loop help and skill
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-29T18:51:17Z"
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
