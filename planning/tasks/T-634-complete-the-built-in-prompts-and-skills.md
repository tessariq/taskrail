---
id: T-634-complete-the-built-in-prompts-and-skills
title: Complete the built-in prompts and skills
status: completed
priority: high
spec_ref: specs/v0.5.0.md#storage-neutral-packaged-skills
dependencies: []
updated_at: "2026-12-30T01:47:29Z"
completion_id: "08697fb3dd936ad6a6822291de457fef"
last_verification_id: "9b41f13402183914f0c56ea788f6ec53"
last_verification_result: pass
last_verified_at: "2026-12-30T01:47:29Z"
last_verified_completion_id: "08697fb3dd936ad6a6822291de457fef"
---

# T-634-complete-the-built-in-prompts-and-skills Complete the built-in prompts and skills

## Description

Found by the T-174 gate check, by reading the texts at 630fe72f. The skill evaluation freezes these
texts, so they must be right before it runs.

- The four spec lenses, both decomposition prompts, and `workflow-adversarial` name no command to read the spec. In local storage the spec has no file at its logical path.
- The `task-implementation` prompt lacks three rules about follow-up tasks and evidence that the spec requires.
- The `taskrail-decompose` skill hard-codes `planning/reviews`.
- The `taskrail-gap` skill gives an import command that a reviewed draft refuses.

Outcome: an agent that follows a built-in prompt or packaged skill literally works in both storage modes and in a project with a renamed planning directory.

## Acceptance

- Each prompt that needs the spec names a command that prints it in both storage modes.
- The `task-implementation` prompt contains every follow-up and evidence rule that the spec requires.
- The commands in both skills run as written, in committed and local storage and with another `planning_dir`.
- Prompts stay storage-neutral, and the skill copies are regenerated.

## Verification Notes

- Real CLI: run each command that a changed text names, in both storage modes.
- Compare the prompt with the spec section on the task implementation prompt, rule by rule.

## Implementation Notes

- 2026-12-30T01:47:28Z: Built-in prompts name the command that reads each managed input and the executable to run; task-implementation has the missing follow-up and evidence rules; packaged skills work with another planning_dir.
- 2026-12-30T01:47:29Z: verification pass id 9b41f13402183914f0c56ea788f6ec53 previous none completion 08697fb3dd936ad6a6822291de457fef
