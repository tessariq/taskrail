---
id: T-512-back-up-edited-skills-in-upgrade
title: Back up edited skills in the layout 2 upgrade
status: completed
priority: high
spec_ref: specs/v0.5.0.md#layout-compatibility-and-upgrade
dependencies: []
updated_at: "2026-12-26T05:56:37Z"
completion_id: "61695369d1ca0511dbc2f7067d7f66c3"
last_verification_id: "7832254acf4fbd8ad1f36071492b6c26"
last_verification_result: pass
last_verified_at: "2026-12-26T05:56:37Z"
last_verified_completion_id: "61695369d1ca0511dbc2f7067d7f66c3"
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

- The upgrade publishes each backup inside its one durable transaction, after the fenced
  marker and before any skill, so a failed backup leaves every skill unreplaced.
- The transaction refuses a skill that changed after its text was read for the backup, and
  a file that appeared at the backup path.
- Copies equal to v0.4.0 get no backup. Eleven digests in the binary identify them, also
  with the `0.0.0-dev` stamp of a `go install` build and with Windows line endings.
- `--json` still does not name backups, as in an ordinary forced refresh, because the
  machine contract fixes the init result.
- 2026-12-26T05:56:37Z: The layout 2 upgrade backs up edited skills beside them, in its transaction and before replacing any skill.
- 2026-12-26T05:56:37Z: verification pass id 7832254acf4fbd8ad1f36071492b6c26 previous none completion 61695369d1ca0511dbc2f7067d7f66c3
