---
id: T-613-keep-merge-drivers-off-generated-state
title: Keep merge drivers off generated state
status: todo
priority: low
spec_ref: specs/v0.5.0.md#parallel-isolated-clone-batches
dependencies: []
updated_at: "2026-12-28T22:25:23Z"
---

# T-613-keep-merge-drivers-off-generated-state Keep merge drivers off generated state

## Description

Found at 2aef0cb by the QA campaign with the real CLI. If `.gitattributes` sets `merge=union`
for `STATE.md` or `*.md`, later candidates of a parallel batch can end as
`integration_failed` with "mapping key already defined". Taskrail projects `STATE.md` again
anyway. At least one task of each batch is still published, and nothing is lost. A sequential
loop, `merge=ours`, or `-merge` works.

Outcome: a merge driver for generated state does not reject a candidate.

## Acceptance

- A parallel batch without other conflicts passes with `merge=union` on `STATE.md`, or a refusal before the first child names the attribute.

## Verification Notes

- Real CLI: a parallel loop with `merge=union` for `STATE.md` and for `*.md`.

## Implementation Notes
