---
id: T-641-quote-the-taskrail-command-in-the-skills
title: Quote the Taskrail command in the skills
status: todo
priority: high
spec_ref: specs/v0.5.0.md#storage-neutral-packaged-skills
dependencies:
    - T-634-complete-the-built-in-prompts-and-skills
updated_at: "2026-12-30T01:39:56Z"
---

# T-641-quote-the-taskrail-command-in-the-skills Quote the Taskrail command in the skills

## Description

Found by T-631 and reproduced with the real CLI. The packaged skills call `${TASKRAIL:-taskrail}` without
quotes. A loop sets `TASKRAIL` to a path inside the project, so a shell splits it when the project path
contains a space, and the child cannot run any Taskrail command. The built-in implementation prompt
already uses quotes. The maintainer approved the quotes for the skills and the spec on 2026-12-30.

The cost is accepted: `TASKRAIL` must name one executable. A value with arguments, such as
`go run ./cmd/taskrail`, no longer works in the skills. A small wrapper script does.

Outcome: an agent that follows a packaged skill reaches Taskrail in a project whose path contains a space.

## Acceptance

- Every command in every packaged skill uses `"${TASKRAIL:-taskrail}"`, and a check fails when an unquoted one is added.
- The committed copies stay identical to the packaged skills.
- Current documentation and `AGENTS.md` files show the same form. Released specs and old changelog entries stay as they are.
- The documentation and the changelog say that `TASKRAIL` names one executable, and what to use instead of a value with arguments.

## Verification Notes

- Real CLI: a loop child that runs the commands as a skill prints them, with a project path with and without a space, before and after the change.
- Run the commands with `TASKRAIL` unset, so that `taskrail` comes from `PATH`.

## Implementation Notes
