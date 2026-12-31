---
id: T-526-release-one-of-several-active-tasks
title: Release one of several active tasks
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies:
    - T-505-match-json-results-to-the-contract
updated_at: "2026-12-31T19:46:42Z"
---

# T-526-release-one-of-several-active-tasks Release one of several active tasks

## Description

Missing capability, found during T-505. When several tasks are `in_progress`, for
example after a merge of branches that each started one, `task release` refuses for
each of them because `current_task` does not name one task consistently. With exactly
two active tasks, an operator can `block` and `unblock` the one that `current_task`
does not name. No command helps in the other cases:

- With three or more active tasks, `block` refuses because several still remain.
- With an empty `current_task`, `block` refuses because the pointer does not match the remaining task.
- When `current_task` names a task that is not active, `block` on that task only leads to the previous case.
- `repair --apply` corrects the counts in all these cases, but the repository stays invalid.

Impact: in those cases a human operator has to edit task statuses by hand, which the
workflow rules otherwise forbid, and an agent has to stop and ask.
`docs/workflow/human-workflow.md` documents this exception. `validate` reports the state, and no data is lost.

Recommendation: let `task release` accept one named active task when several are
active, and let it set `current_task` when exactly one active task remains.

## Acceptance

- With several active tasks, an operator reaches a valid repository through Taskrail commands alone, and chooses which task stays active.
- With one active task, `task release` behaves as before.
- `docs/workflow/human-workflow.md` and `docs/commands.md` no longer contain the exception.

## Verification Notes

- Merge two branches that each started a different task, then use only the CLI until `validate` passes.

## Implementation Notes
