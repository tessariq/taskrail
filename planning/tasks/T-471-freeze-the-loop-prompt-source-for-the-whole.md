---
id: T-471-freeze-the-loop-prompt-source-for-the-whole
title: Freeze the loop prompt source for the whole invocation
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-432-make-loop-result-file-diagnostics-match-schema
updated_at: "2026-12-25T02:31:45Z"
completion_id: "ca3d90c4477e42c32aa8f71b22532b03"
last_verification_id: "5530be60c46e007ab2fd37601c3a80de"
last_verification_result: pass
last_verified_at: "2026-12-25T02:31:45Z"
last_verified_completion_id: "ca3d90c4477e42c32aa8f71b22532b03"
---

# T-471-freeze-the-loop-prompt-source-for-the-whole Freeze the loop prompt source for the whole invocation

## Description

The spec freezes the prompt source, path, template bytes, and template hash for a
whole loop invocation. Later sequential iterations and parallel worker clones
read the template again. Since T-432 they refuse a replacement whose digest is
not authorized, but an authorized replacement that disappears between iterations,
or exists in the source worktree and not in the clone, silently becomes the
builtin prompt. `checkLoopIntegrity` cannot notice, because it compares the
prompt with itself.

## Acceptance

- A sequential iteration or parallel worker whose prompt source, path, or template
  digest differs from the one frozen at invocation starts no child and reports
  `prompt_changed`.
- Unchanged builtin and authorized replacement prompts still run in sequential
  and parallel loops.

## Verification Notes

- Delete an authorized replacement between iterations, and run a batch whose
  replacement is an ignored file absent from the clone; no child may start.

## Implementation Notes

- 2026-12-25T02:31:44Z: The loop records the implementation prompt's source, path and template SHA-256 at the start and compares every later sequential child and parallel worker with it. A difference starts no child and reports prompt_changed. checkLoopIntegrity no longer compares the prompt with itself; a child that edits a prompt file is still reported once as a frozen input change. Integration prompts were already frozen, because they render from the source snapshot taken at the start.
- 2026-12-25T02:31:45Z: verification pass id 5530be60c46e007ab2fd37601c3a80de previous none completion ca3d90c4477e42c32aa8f71b22532b03
