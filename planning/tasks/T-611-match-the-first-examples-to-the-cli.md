---
id: T-611-match-the-first-examples-to-the-cli
title: Match the first examples and the loop skill to the CLI
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#storage-neutral-packaged-skills
dependencies: []
updated_at: "2026-12-28T22:25:21Z"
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
