---
id: T-512-back-up-edited-skills-in-upgrade
title: Back up edited skills in the layout 2 upgrade
status: todo
priority: high
spec_ref: specs/v0.5.0.md#layout-compatibility-and-upgrade
dependencies: []
updated_at: "2026-12-26T04:39:47Z"
---

# T-512-back-up-edited-skills-in-upgrade Back up edited skills in the layout 2 upgrade

## Description

Bug, reproduced at 5841f22 while working on T-502. In a layout 1 repository with
committed storage, `taskrail init --apply --with-skills --force --confirm-quiescent`
overwrites an edited packaged skill without a backup and does not say so. Git can
restore the edit only if it was committed. The upgrade requires `--with-skills
--force` when stamped skills need it, and the help text of `--force` promises a backup.

Running `init --with-skills --force` without `--apply` first makes the backup;
`docs/commands.md` and `docs/migration.md` say so until this is fixed.

Outcome: the layout 2 upgrade never destroys an edited skill.

## Acceptance

- An upgrade that replaces an edited skill keeps its bytes in a backup beside the skill and names it, as an ordinary forced refresh does.
- A backup that cannot be written leaves the skill, the marker and the state unchanged.
- A rolled-back or recovered upgrade leaves no partial backup set.
- The two documentation notes about the missing backup are removed.

## Verification Notes

- Real CLI: upgrade a layout 1 repository with an uncommitted edit in `.agents` and in a `.claude` reference file.

## Implementation Notes
