---
id: T-611-match-the-first-examples-to-the-cli
title: Match the first examples and the loop skill to the CLI
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#storage-neutral-packaged-skills
dependencies: []
updated_at: "2026-12-29T01:12:00Z"
completion_id: "6dfb0f965ac704a81e185a2c63af5884"
last_verification_id: "6d32e6afef1bdb19d0cb6e9fc5fe59bd"
last_verification_result: pass
last_verified_at: "2026-12-29T01:12:00Z"
last_verified_completion_id: "6dfb0f965ac704a81e185a2c63af5884"
---

# T-611-match-the-first-examples-to-the-cli Match the first examples and the loop skill to the CLI

## Description

Found at 2aef0cb by following the documentation literally:

- The first use case in `README.md` types `taskrail start T-001`, `complete T-001`, and `verify T-001`. The commands refuse, because the ID needs its slug.
- The `taskrail-loop` skill says that parallel review delivery with a check always refuses. `docs/loop.md` documents `--review-protocol checked-combined-v1`, which allows it.
- No user document says that replacing both `task-implementation` and `loop-integration` makes a parallel loop impossible, because one flag authorizes only one hash. None names the directory for replacement prompts.

Outcome: the first example works as typed, and the skill and the documentation match the CLI.

## Acceptance

- The commands of the first README use case work in a new project as printed, or show plainly which part to replace.
- The skill names the protocol flag and what it needs, and still says to stop without it.
- The documentation names the prompt directory and the limit for two replaced prompts.

## Verification Notes

- Real CLI: type the README commands in a new project, and compare the skill with `taskrail loop --help` and `docs/loop.md`.

## Implementation Notes

- 2026-12-29T01:12:00Z: README examples use full task IDs and run as printed in a new project. The loop skill offers --review-protocol checked-combined-v1 with its prerequisites and stops without them. docs/loop.md names the prompt directories, the limit for two different replacements, and what a sequential check cannot see.
- 2026-12-29T01:12:00Z: verification pass id 6d32e6afef1bdb19d0cb6e9fc5fe59bd previous none completion 6dfb0f965ac704a81e185a2c63af5884
