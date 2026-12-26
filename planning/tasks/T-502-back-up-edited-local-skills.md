---
id: T-502-back-up-edited-local-skills
title: Back up edited skills on a forced refresh in local mode
status: todo
priority: high
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T03:25:22Z"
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
