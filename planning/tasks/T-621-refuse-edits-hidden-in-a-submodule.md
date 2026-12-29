---
id: T-621-refuse-edits-hidden-in-a-submodule
title: Refuse edits that a child hides in a submodule
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-29T02:50:27Z"
---

# T-621-refuse-edits-hidden-in-a-submodule Refuse edits that a child hides in a submodule

## Description

Found at a7a0db4 by the second QA round, on Linux with the real CLI and a scripted child. The child
of a sequential loop edits a file inside a submodule and runs `update-index --skip-worktree` for it
inside the submodule. The loop reports `completed_pass` with `git.clean: true`, although no commit
contains the edit. Without the flag, the loop stops with `delivery_dirty`, as `docs/loop.md` says.

T-609 refuses the same edit in the main repository. It needs a submodule and an agent that hides
its change there, so ordinary runs do not meet it.

Outcome: a loop does not report success while its child hides an edit inside a submodule.

## Acceptance

- An edit that the child hides with either flag inside a submodule, also a nested one, stops the loop and names the file.
- Flags and edits that the user had in a submodule before the loop do not stop it.

## Verification Notes

- Real CLI with a scripted child: both flags, sequential and parallel, and the control without a flag.

## Implementation Notes
