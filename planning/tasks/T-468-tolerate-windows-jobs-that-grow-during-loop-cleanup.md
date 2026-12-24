---
id: T-468-tolerate-windows-jobs-that-grow-during-loop-cleanup
title: Tolerate Windows jobs that grow during loop cleanup
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-461-stop-parallel-batches-after-surviving-children
updated_at: "2026-12-24T05:32:21Z"
---

# T-468-tolerate-windows-jobs-that-grow-during-loop-cleanup Tolerate Windows jobs that grow during loop cleanup

## Description

On Windows, cleanup can report a containment error although the job then empties.
`windowsJobMembers` reads the member count and then the list; a process that
joins in between makes the second query fail with `ERROR_MORE_DATA`. Cleanup
terminates the job and confirms that it drained, but still returns that first
error. Found by source review in T-461 and not reproduced on Windows.

The code predates T-461, where the error failed one candidate. Since T-461 it
stops the whole parallel batch.

Outcome: a Windows job that is confirmed empty after termination is contained,
even if it grew while Taskrail listed its members.

## Acceptance

- A job that grows between the two membership queries and then drains yields no containment error.
- A process that starts after the waiters open is waited for within the existing grace before it counts as a survivor.
- Known survivors and jobs that cannot be inspected after termination still report an error.

## Verification Notes

- Windows test with a child that keeps starting processes until a short timeout, repeated enough to hit the window.
- Check first whether a terminated process can stay listed in the job; one public report says the list empties at once.

## Implementation Notes
