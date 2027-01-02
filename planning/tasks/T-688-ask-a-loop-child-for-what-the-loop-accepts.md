---
id: T-688-ask-a-loop-child-for-what-the-loop-accepts
title: Ask a loop child for what the loop accepts
status: todo
priority: medium
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-02T09:27:56Z"
---

# T-688-ask-a-loop-child-for-what-the-loop-accepts Ask a loop child for what the loop accepts

## Description

Found by the v0.5.0 release gate at cd7fa48, by reading. Three texts do not match what a loop accepts from a
child:

- The `task-implementation` prompt says that a caller may authorize naming a local Taskrail task or path in a commit. With local storage, a loop refuses that commit anyway.
- `autonomous-task` and `autonomous-backlog` tell the agent to block a task, verify it as failed, "and stop". The commit follows in a later step. With committed storage, a child that stops there leaves uncommitted files, and the loop ends as `invalid_postflight`.
- "Replacement prompts" in `docs/loop.md` does not say that a replacement must ask for exactly one commit.

No work is lost.

Outcome: the prompt, the skills, and the guide ask for what the loop accepts.

## Acceptance

- The prompt says that a loop refuses these names even if a caller allows them.
- The blocked and rework branches say "apply the commit step, then stop".
- The guide lists what a replacement prompt must ask for.

## Verification Notes

- Real CLI: a loop with a child that follows each text literally, with committed and with local storage.
- A skill change needs a new skill evaluation before its release.

## Implementation Notes
