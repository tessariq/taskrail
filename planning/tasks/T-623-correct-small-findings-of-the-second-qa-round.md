---
id: T-623-correct-small-findings-of-the-second-qa-round
title: Correct small findings of the second QA round
status: todo
priority: low
spec_ref: specs/v0.5.0.md#goals
dependencies: []
updated_at: "2026-12-29T02:50:29Z"
---

# T-623-correct-small-findings-of-the-second-qa-round Correct small findings of the second QA round

## Description

Found at a7a0db4 by the second QA round, on Linux with the real CLI. None of these loses work:

- If the last removal of `mutation.lock` fails, `block --json` and `spec add --json` report `applied: false`, although the change is on disk. The machine contract requires `true` once the operation committed. Seen only with an injected file error; `lock clear`, as printed, frees the project.
- With a relative `TMPDIR`, a parallel batch fails with `loop child repository root must be absolute` only after its workers ran. With `TMPDIR=.` the workspace left in the project also stops the next loop.
- An unknown key such as `owner` in a v0.4.0 task stops the upgrade with `unknown field`. The message does not say to remove the line, and `validate` accepts the task.
- Outside a Git repository, `init`, `status`, and `validate` say only `managed repository root not found`, not to run `git init`.
- After a killed writer, `mutation.lock.staging-*` files and `completed-transactions/<id>/originals` can stay below `.git/taskrail`. They block nothing, but nothing removes them and no document names them.

Outcome: these cases work, or refuse early and name the next step.

## Acceptance

- Each case gives a correct result, or a message that names the cause and what to do.
- Leftovers of a killed writer are removed later, or documented as safe to delete.

## Verification Notes

- Repeat each case with the real CLI, the first one with an injected error.

## Implementation Notes
