---
id: T-682-tell-an-agent-about-the-check
title: Tell an agent about the check
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:42:58Z"
---

# T-682-tell-an-agent-about-the-check Tell an agent about the check

## Description

Idea from the v0.5.0 spec review (ADDS-303). A child of a loop is not told about the `--check` that judges
its work. It can complete a task and only then does the check fail. A completed task cannot be started
again.

Outcome: an agent can run the check before it completes its task.

## Acceptance

- The prompt names the check and asks the agent to run it before `complete`.
- Without `--check`, the prompt says nothing about one.

## Verification Notes

- Real CLI: read the prompt of a loop preview with and without `--check`, sequential and parallel.

## Implementation Notes
