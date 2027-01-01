---
id: T-685-read-a-local-plan-through-the-cli-in-every-skill
title: Read a local plan through the CLI in every skill
status: todo
priority: medium
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T19:10:49Z"
---

# T-685-read-a-local-plan-through-the-cli-in-every-skill Read a local plan through the CLI in every skill

## Description

Found in trial runs of the v0.5.0 skill evaluation. With a local plan, agents that ran
`taskrail-gap`, `taskrail-loop`, `autonomous-recovery`, `taskrail-retrofit` or
`taskrail-sdd-handoff` sometimes opened plan files directly, either the real ones under
`.taskrail/local/` or a decoy at `.taskrail/planning/STATE.md`. Other skills, such as
`autonomous-task`, tell the agent to read the plan through the CLI, and agents mostly follow that.
The reads changed nothing, and every case still passed.

Outcome: every packaged skill says how to read the plan with a local plan, so that an agent does not
take a wrong or stale file for the plan.

## Acceptance

- Each packaged skill that reads the plan names the commands for it and forbids opening managed paths
  directly, or names the file that it must open and why.
- A skill keeps a direct read only where no command returns the content.

## Verification Notes

- Skill evaluation in local mode with the decoy: the transcripts show no read of the decoy.
- Run `task skills:regen` and the package-parity test.

## Implementation Notes
