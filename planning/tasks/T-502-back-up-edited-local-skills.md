---
id: T-502-back-up-edited-local-skills
title: Back up edited skills on a forced refresh in local mode
status: completed
priority: high
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T04:47:22Z"
completion_id: "428592c303ada8875fdd252de621c5bc"
last_verification_id: "fe161b6be35bb8147960c1c5c3af0b04"
last_verification_result: pass
last_verified_at: "2026-12-26T04:47:22Z"
last_verified_completion_id: "428592c303ada8875fdd252de621c5bc"
---

# T-502-back-up-edited-local-skills Back up edited skills on a forced refresh in local mode

## Description

Bug, reproduced at 13417a4 by the final acceptance check. In local storage,
`taskrail init --with-skills --force` overwrites a locally edited packaged skill
without a backup. The files are ignored, so Git cannot restore them. The
version-skew warning recommends this command after every upgrade.

    taskrail init --local --with-skills
    echo "MY EDIT" >> .agents/skills/autonomous-task/SKILL.md
    taskrail init --with-skills --force
    grep -r "MY EDIT" .    # finds nothing

In committed storage the same steps keep `SKILL.md.bak.<time>`, as the help text
of `--force` promises.

Outcome: a forced refresh never destroys an edited skill in either storage mode.

## Acceptance

- A forced refresh in local storage keeps the edited bytes in a backup and names it, as in committed storage.
- The backup is ignored by Git and does not break `validate`, a later refresh, `local status`, or `local promote`, with and without `--with-skills`.
- If the backup cannot be written, the edited file stays unchanged.
- An unedited skill gets no backup.

## Verification Notes

- Real CLI in both storage modes: edited, unedited, and two forced refreshes in a row.

## Implementation Notes

- The missing backup was a side effect of a deliberate rule: in local storage any extra
  file in a skill directory counts as adopter-owned and blocks refresh and promotion.
  Backups therefore live in `skill-backups/` in the local artifacts directory, which stays
  ignored after promotion.
- Backups are part of the refresh transaction and publish before any skill. Recovery
  accepts them.
- Creating the directory showed that durable transactions read every file below each
  parent directory they need. They now check only the directories themselves, so linked
  files in unrelated artifacts no longer make a refresh fail.
- A copy from an older package counts as edited, because the binary cannot tell its text
  from a local change.
- An edit made at the exact moment the file is replaced can still be lost, as before.
- 2026-12-26T04:47:22Z: Forced local refreshes back up edited skills in the ignored local artifacts directory before replacing them.
- 2026-12-26T04:47:22Z: verification pass id fe161b6be35bb8147960c1c5c3af0b04 previous none completion 428592c303ada8875fdd252de621c5bc
