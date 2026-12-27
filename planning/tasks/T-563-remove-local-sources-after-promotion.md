---
id: T-563-remove-local-sources-after-promotion
title: Remove local sources only after a promotion
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-27T08:26:28Z"
---

# T-563-remove-local-sources-after-promotion Remove local sources only after a promotion

## Description

Found at e8ee27a on Linux by the acceptance check with the real CLI. A trace of `local promote --apply` shows that it removes the
local plan before it publishes the committed files. The spec removes the sources only after the
committed candidate validates. In between, the originals exist only in the transaction store
under `.git/taskrail`. Every recovery that got as far as the transaction restored them, so no
loss was seen.

Outcome: a promotion removes its local sources only after the committed plan was published and
validated.

## Acceptance

- At every step of a promotion, either the local sources or the complete committed plan exist outside the transaction store.
- Recovery after a kill at every step still finishes or restores.

## Verification Notes

- Stop a promotion after each filesystem step and list both plans.

## Implementation Notes
