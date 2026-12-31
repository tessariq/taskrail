---
id: T-646-check-the-task-status-in-the-verify-skill
title: Check the task status in the verify skill
status: todo
priority: low
spec_ref: specs/v0.5.0.md#verify-lifecycle-advisory
dependencies: []
updated_at: "2026-12-31T18:46:26Z"
---

# T-646-check-the-task-status-in-the-verify-skill Check the task status in the verify skill

## Description

Found during T-635 at a84c93bd. Step 4 of the packaged `autonomous-verify` skill records a passing
verification without telling the agent to check that the task is completed. The CLI accepts the
record and prints a warning, which an agent can miss.

Outcome: an agent that follows the skill knows whether the task it verifies is completed.

## Acceptance

- The skill says what to do when the task is not completed before a pass is recorded.
- The advice agrees with the warning that the CLI prints.

## Verification Notes

- Follow the skill with the real CLI on a completed task and on one in progress.

## Implementation Notes
