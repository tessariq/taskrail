---
id: T-474-report-loop-interrupts-as-interrupts
title: Report an interrupted loop as interrupted
status: completed
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-24T21:49:12Z"
completion_id: "70b433a93cddf25ce3a1c67e5333523e"
last_verification_id: "0dc865dc8ce4d653aab089d2e0d4e897"
last_verification_result: pass
last_verified_at: "2026-12-24T21:49:12Z"
last_verified_completion_id: "70b433a93cddf25ce3a1c67e5333523e"
---

# T-474-report-loop-interrupts-as-interrupts Report an interrupted loop as interrupted

## Description

Bug, reproduced at f7a6713 by the loop safety QA. After SIGINT during a parallel
batch, the coordinator goes on integrating finished workers and starts the check
and the aggregate child, which end at once. A valid task is then reported as
`integration_failed` with "integration check failed", and the batch says that the
aggregate child did not pass. The only hint of the interrupt is
`context canceled` inside the check evidence. In sequential runs, SIGINT between
two tasks can still launch the next child, which is then reported as
`child_failed`. An interrupt during publication can report `publish_failed`
without naming the interrupt. Nothing wrong is published.

The spec says a handled interrupt drains contained processes and then publishes
`child_failed` when possible (specs/v0.5.0.md#cross-platform-autonomous-loop).

Outcome: an interrupted loop starts nothing new and says that it was interrupted.
A sequential child interrupted after it exits zero belongs to
T-470-explain-every-stopped-loop-in-the-result-file.

## Acceptance

- After a handled interrupt, no further child, check, or aggregate child starts, in sequential and parallel runs.
- The result names the interrupt as the reason and does not blame a finished task, the caller's check, or the aggregate child.
- Nothing is published after an interrupt that arrives before publication starts, and retained workspaces follow `--keep-workspaces`.
- Uninterrupted runs and timeouts keep their outcomes.

## Verification Notes

- Interrupt tests while a worker runs, between integration and the check, before the aggregate child, and between two sequential tasks.

## Implementation Notes

- 2026-12-24T21:49:11Z: An interrupted loop starts nothing new, ends as child_failed with an interrupted violation naming the step and signal, and keeps the outcomes of finished tasks, checks, and publication. Windows Ctrl-C exit codes are T-482.
- 2026-12-24T21:49:12Z: verification pass id 0dc865dc8ce4d653aab089d2e0d4e897 previous none completion 70b433a93cddf25ce3a1c67e5333523e
