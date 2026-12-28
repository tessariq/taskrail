---
id: T-595-upgrade-beside-a-linked-skill-directory
title: Upgrade beside a linked skill directory
status: completed
priority: high
spec_ref: specs/v0.5.0.md#layout-compatibility-and-upgrade
dependencies: []
updated_at: "2026-12-28T16:40:21Z"
completion_id: "cb233ab70dd88b1427b5c45d1d0744d0"
last_verification_id: "4dd75f6883490ad439c69dd3c13da9ab"
last_verification_result: pass
last_verified_at: "2026-12-28T16:40:21Z"
last_verified_completion_id: "cb233ab70dd88b1427b5c45d1d0744d0"
---

# T-595-upgrade-beside-a-linked-skill-directory Upgrade beside a linked skill directory

## Description

Bug, reproduced at a9bd66f on Linux with the real CLI. Some repositories share one skill
directory between assistants, for example `.claude/skills` as a symlink to
`../.agents/skills`. v0.4.0 installs skills there. The upgrade then cannot finish:

- Without `--with-skills --force` it demands those flags.
- With them it stops with `entry is not a regular unlinked file: "skills" is not a plain directory`, without a next step.
- `next`, `start` and `task new` require layout 2, so v0.5 cannot change the plan.

The same link gives misleading errors on a fresh start:

- `init --with-skills`: `transaction conflict: ... changed between the recheck and its publication`, after it created directories.
- `init --local --with-skills`: `inspect Git skill exclusions: exit status 128`.

The spec refuses symlink traversal for managed destinations, so the refusal itself is
intended. Removing the link, upgrading, and restoring the link afterwards works.

Outcome: a linked skill directory is refused before any write, and the message names the link and steps that work.

## Acceptance

- The upgrade, `init --with-skills`, a forced refresh, and `init --local --with-skills` refuse before any write, name the linked path, and print steps that work when followed exactly.
- This covers a link at `.claude`, at either `skills` directory, and at one skill.
- `docs/migration.md` names the requirement and the steps.
- Commands that do not touch skills still work beside such a link.

## Verification Notes

- Real CLI: install with v0.4.0 through the link, commit, upgrade, and follow only the printed steps. Repeat for the fresh and the local start.

## Implementation Notes

- 2026-12-28T16:40:21Z: Every command that writes skills refuses beside a link before any write, names each link, and prints steps that keep it. T-601 holds the promotion without skills.
- 2026-12-28T16:40:21Z: verification pass id 4dd75f6883490ad439c69dd3c13da9ab previous none completion cb233ab70dd88b1427b5c45d1d0744d0
