---
id: T-683-read-the-notes-through-a-command
title: Read the notes through a command
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:42:59Z"
---

# T-683-read-the-notes-through-a-command Read the notes through a command

## Description

Idea from the v0.5.0 spec review (ADDS-304). `NOTES.md` holds context that a human wrote for the project,
but no built-in prompt mentions it and no command prints it. With a local plan, skills may not open its
physical path, so they cannot read it.

Outcome: an agent can find and read the notes in both storage modes.

## Acceptance

- A read-only command prints the notes, and the implementation prompt and the task skills mention it.
- No command writes them.

## Verification Notes

- Real CLI: read the notes with a committed and a local plan, and without a notes file.

## Implementation Notes
