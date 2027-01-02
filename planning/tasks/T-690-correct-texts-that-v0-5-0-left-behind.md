---
id: T-690-correct-texts-that-v0-5-0-left-behind
title: Correct texts that v0.5.0 left behind
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-02T09:27:58Z"
---

# T-690-correct-texts-that-v0-5-0-left-behind Correct texts that v0.5.0 left behind

## Description

Found by the v0.5.0 release gate at cd7fa48, by reading. These texts contradict newer ones or leave out a step:

- `specs/v0.5.0.md`, "Layout Compatibility And Upgrade", starts with "an older binary must not silently ignore it". The same section says later that v0.3.0 and older do.
- The same spec names the built-in `loop-integration` prompt for an integration child, although a replacement is allowed.
- "Previewing a run" in `docs/loop.md` promises the implementation prompt. The preview of a parallel loop has none.
- `docs/workflow/releasing.md` has no step that pushes `main` and waits for green checks before the tag.

Outcome: each rule is stated once and correctly, and the release checklist is complete.

## Acceptance

- The four texts match the current behavior and the later text.

## Verification Notes

- Compare the preview text with a sequential and a parallel `loop --dry-run --json`.

## Implementation Notes
