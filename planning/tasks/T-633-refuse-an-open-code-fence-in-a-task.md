---
id: T-633-refuse-an-open-code-fence-in-a-task
title: Refuse an open code fence in a task body
status: completed
priority: high
spec_ref: specs/v0.5.0.md#outcome-focused-task-authoring
dependencies: []
updated_at: "2026-12-30T01:22:02Z"
completion_id: "f9d92b4a4443be6544aee4234cf97f4b"
last_verification_id: "dd8b8ebca1164ddeffb481e4d56fab5b"
last_verification_result: pass
last_verified_at: "2026-12-30T01:22:02Z"
last_verified_completion_id: "f9d92b4a4443be6544aee4234cf97f4b"
---

# T-633-refuse-an-open-code-fence-in-a-task Refuse an open code fence in a task body

## Description

Found by the T-174 gate check and reproduced with the real CLI at 11e7d29. `task author` accepts a
body with a code fence that is never closed, and `validate` passes. The headings that follow are then
inside the fence, so a loop rejects a correct `complete` and `verify` with `selected_task_mutation`.
With the fence closed, the same run ends as `completed_pass`.

Outcome: a body that Taskrail accepts does not make a loop reject correct work because of an open fence.

## Acceptance

- `task author` refuses a body with an unclosed fence before any write, in preview and apply, and names the line where the fence opens.
- Every other command that accepts a task body, such as a reviewed import, does the same.
- Closed fences with backticks or tildes, longer fences, nested fences, and indented fences are judged as Markdown defines them.
- A task file that already has an open fence is not changed or damaged, and the documentation says how to correct it.

## Verification Notes

- Real CLI: author each form, then run a one-task loop on every accepted body.

## Implementation Notes

- 2026-12-30T01:22:01Z: task author, review publish --type decomposition, and the reviewed import refuse a body with an open code fence and name its line. task author also keeps all Implementation Notes of a file with mixed line endings.
- 2026-12-30T01:22:02Z: verification pass id dd8b8ebca1164ddeffb481e4d56fab5b previous none completion f9d92b4a4443be6544aee4234cf97f4b
