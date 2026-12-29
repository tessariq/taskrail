---
id: T-619-name-new-skills-after-an-upgrade
title: Name or install new skills during an upgrade
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#layout-compatibility-and-upgrade
dependencies: []
updated_at: "2026-12-29T18:30:47Z"
completion_id: "15aee0b111bc81137061c7b69bba1d2c"
last_verification_id: "1f128032fd08c2678ee80213f7de334e"
last_verification_result: pass
last_verified_at: "2026-12-29T18:30:47Z"
last_verified_completion_id: "15aee0b111bc81137061c7b69bba1d2c"
---

# T-619-name-new-skills-after-an-upgrade Name or install new skills during an upgrade

## Description

Found at a7a0db4 by the second QA round, on Linux with the real CLI. After an upgrade of a v0.4.0
project with skills (`init --apply --confirm-quiescent --with-skills --force`), the 11 old skills
are refreshed. The five skills that are new in v0.5.0 are missing: `taskrail-loop`,
`taskrail-sdd-handoff`, `taskrail-spec-review`, `taskrail-task-review`, and
`taskrail-workflow-adversarial`. Neither the output nor `docs/migration.md` says so. A second
`init --with-skills` installs them.

Every project that upgrades with skills meets this. Nothing is lost.

Outcome: an upgrade with skills installs the new skills, or names them and the command that does.

## Acceptance

- After the documented upgrade, a user has all packaged skills or reads which command adds the missing ones.
- `docs/migration.md` describes the same behavior.

## Verification Notes

- Real CLI: `init --with-skills` with v0.4.0, commit, upgrade, and compare the skill directories with a fresh project.

## Implementation Notes

- 2026-12-29T18:30:47Z: The upgrade installs missing packaged skills in its own transaction, in the assistant directories that already have packaged skills, or in both if neither has any. The preview lists them if an installed skill needs the refresh. The spec leaves this open and needed no change.
- 2026-12-29T18:30:47Z: verification pass id 1f128032fd08c2678ee80213f7de334e previous none completion 15aee0b111bc81137061c7b69bba1d2c
