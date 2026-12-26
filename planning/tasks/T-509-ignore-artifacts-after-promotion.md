---
id: T-509-ignore-artifacts-after-promotion
title: Ignore artifacts after a local promotion
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T20:47:12Z"
completion_id: "f9568ed2eb42d01e23798c94ca552f84"
last_verification_id: "7ed4cd2c50ebb66638baee960f6cacfe"
last_verification_result: pass
last_verified_at: "2026-12-26T20:47:12Z"
last_verified_completion_id: "f9568ed2eb42d01e23798c94ca552f84"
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

- 2026-12-26T20:47:12Z: Promotion asks init's own ignore decision for the committed target and publishes .gitignore in the promotion transaction, or keeps it bound when it already names the artifacts directory. Binding a file in the repository root made the durable engine read the whole repository and refuse unrelated links, so it now opens only that file; this also helps the layout 2 upgrade. The shared decision now reads CRLF, byte order marks, tabs, and pattern characters as Git does and no longer trusts block markers alone. A hard-linked file that needs a write refuses in preview and apply. Recovery of a promotion without --with-skills no longer fails when skills are installed; that bug was older.
- 2026-12-26T20:47:12Z: verification pass id 7ed4cd2c50ebb66638baee960f6cacfe previous none completion f9568ed2eb42d01e23798c94ca552f84
