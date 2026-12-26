---
id: T-516-promote-with-linked-evidence
title: Promote with hard-linked files in the artifacts
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T04:39:49Z"
---

# T-516-promote-with-linked-evidence Promote with hard-linked files in the artifacts

## Description

Bug, reproduced at 5841f22 while working on T-502. If the local artifacts contain a
hard-linked file, for example from a local `git clone` in a manual-test sandbox, `local
promote --apply` refuses with "entry is not a regular unlinked file". The preview and
`local status` report the same repository as ready. Nothing is lost, but the message
does not name the path or what to do.

Outcome: unrelated artifacts do not block a promotion, and the preview agrees with apply.

## Acceptance

- `local promote --apply` succeeds with hard-linked files in the artifacts directory.
- For anything that still blocks, the preview refuses too and names the path.

## Verification Notes

- Real CLI: preview, `local status` and apply with a hard link, a symlink and a FIFO in the artifacts.

## Implementation Notes
