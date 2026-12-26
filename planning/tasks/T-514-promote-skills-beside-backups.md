---
id: T-514-promote-skills-beside-backups
title: Promote pending skills beside their backups
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T04:39:48Z"
---

# T-514-promote-skills-beside-backups Promote pending skills beside their backups

## Description

Bug, reproduced at 5841f22 while working on T-502. After `local promote --apply`
without `--with-skills`, storage is committed but the skills are still ignored. A
forced refresh then writes `SKILL.md.bak.<time>` beside an edited skill, as committed
storage does, and `local promote --with-skills` refuses with "contains adopter-owned
content" until the user moves the backup away. Nothing is lost or published.

Outcome: a skill backup never blocks the pending promotion of the skills.

## Acceptance

- After a forced refresh of an edited skill in the pending state, `local promote --with-skills --apply` succeeds.
- The backup is not published unnoticed: it stays ignored, or the preview and the result name it.
- Any other extra file in a skill directory still refuses.

## Verification Notes

- Real CLI: promote without skills, edit a skill, refresh with `--force`, then promote with skills.

## Implementation Notes
