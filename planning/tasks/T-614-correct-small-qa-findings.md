---
id: T-614-correct-small-qa-findings
title: Correct small findings of the first QA round
status: todo
priority: low
spec_ref: specs/v0.5.0.md#goals
dependencies: []
updated_at: "2026-12-28T22:25:24Z"
---

# T-614-correct-small-qa-findings Correct small findings of the first QA round

## Description

Found at 2aef0cb by the QA campaign with the real CLI. None of these loses work:

- A reviewed import keeps CRLF in a task body, as documented. `task dependency add` and `remove` then refuse that task.
- A loop delivers a `next_action` that its child edited by hand in `STATE.md`. `repair` keeps it, and the next `next` corrects it.
- A check that changes itself is refused correctly on its next run, but the message ends in `<nil>`.
- `GIT_GLOB_PATHSPECS=1` fails a parallel batch only after its workers ran. T-589 covers similar settings.
- A replacement prompt that is a symlink is refused with "changed while inspecting".

Outcome: these cases work, or refuse early with the real reason.

## Acceptance

- Each case gives a correct result or a message that names the cause.

## Verification Notes

- Repeat each case with the real CLI.

## Implementation Notes
