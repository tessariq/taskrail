---
id: T-619-name-new-skills-after-an-upgrade
title: Name or install new skills during an upgrade
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#layout-compatibility-and-upgrade
dependencies: []
updated_at: "2026-12-29T02:50:25Z"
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
