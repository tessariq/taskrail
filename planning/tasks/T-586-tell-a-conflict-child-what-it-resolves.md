---
id: T-586-tell-a-conflict-child-what-it-resolves
title: Tell a conflict child what it resolves
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#parallel-isolated-clone-batches
dependencies: []
updated_at: "2026-12-28T07:18:34Z"
completion_id: "0785244479ac699ae6d02ba31dcca1fa"
last_verification_id: "325bebe072d2ec88ba614503427d259a"
last_verification_result: pass
last_verified_at: "2026-12-28T07:18:34Z"
last_verified_completion_id: "0785244479ac699ae6d02ba31dcca1fa"
---

# T-586-tell-a-conflict-child-what-it-resolves Tell a conflict child what it resolves

## Description

Gap against the spec, seen at 1335f4f. The child that resolves a replay conflict gets a prompt
that names only its role, two commits, and the storage mode. It tells the child to use the
"coordinator-provided task, specification, candidate, conflict, and worker evidence context",
but contains none of it. The spec requires a prompt bound to the candidate, the task and spec
contracts, the worker evidence, and the exact conflict. Taskrail already computes most of these
values and declares tokens for them, but the built-in template does not use them.

Every conflict in a parallel loop is affected. The child has to guess which task it serves,
which makes a wrong resolution more likely.

Two related defects:

- `CONFLICT_PATHS` splits a path that contains a space: `a b.txt` becomes `a,b.txt`.
- The aggregate child declares fewer tokens. A replacement prompt that uses `{{TASK_ID}}`
  passes `prompt show` and the dry run, and then fails a finished batch.

Outcome: a conflict child is told which task, spec, candidate, and files it works on.

## Acceptance

- The rendered prompt of a conflict child names the task and its file, the spec, the candidate commit, the exact conflicted paths, and the worker evidence, and says which changes Taskrail rejects.
- The rendered prompt of an aggregate child says that the conflict section does not apply to it and that its empty fields are intended.
- Conflicted paths with spaces, commas, quotes, line breaks, and non-ASCII letters are unambiguous and do not read as instructions.
- A replacement prompt can use every declared token, and both roles render it. One with an undeclared or malformed token is refused before any task runs, also in a dry run.

## Verification Notes

- Real CLI: save the prompts that scripted conflict and aggregate children receive. Parallel loops refuse local storage, so committed storage covers them.

## Implementation Notes

- 2026-12-28T07:18:34Z: Both integration roles render one prompt that names task, spec, candidate, ASCII-quoted conflicted files, and the worker's reports in its clone. Parallel loops refuse replacement prompts with undeclared tokens before any worker runs.
- 2026-12-28T07:18:34Z: verification pass id 325bebe072d2ec88ba614503427d259a previous none completion 0785244479ac699ae6d02ba31dcca1fa
