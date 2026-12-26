---
id: T-509-ignore-artifacts-after-promotion
title: Ignore artifacts after a local promotion
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T03:25:31Z"
---

# T-509-ignore-artifacts-after-promotion Ignore artifacts after a local promotion

## Description

Bug, reproduced at 13417a4 by the final acceptance check. `taskrail init` in committed
storage makes the artifacts directory ignored. `local promote --apply` turns a
repository into committed storage without that rule. The next `verify` leaves
`planning/artifacts/…` untracked, so `git add -A` commits transient evidence, and
`prompt render … --review` refuses until the user runs `taskrail init`.

Outcome: a promoted repository protects its artifacts like an initialized one.

## Acceptance

- After promotion, the artifacts directory is effectively ignored, and `verify` leaves no untracked artifact.
- The preview and the result name the ignore change, and apply publishes it with the rest of the promotion or not at all.
- An existing `.gitignore` keeps its bytes and line endings, and no duplicate rule is added.
- Uncommitted user changes in `.gitignore` are not lost.

## Verification Notes

- Real CLI: promote without a `.gitignore`, with one, with the rule already present, and with a configured artifacts directory; then verify a task and render a review prompt.

## Implementation Notes
