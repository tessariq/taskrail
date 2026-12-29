---
id: T-403-name-non-portable-review-id-refusals
title: Name non-portable review ids in prompt path refusals
status: completed
priority: low
spec_ref: specs/v0.5.0.md#workflow-prompt-catalog-and-overrides
dependencies: []
updated_at: "2026-12-29T17:53:05Z"
completion_id: "ea01f35a0a97300b1aee7e63ba2b3bb6"
last_verification_id: "72d7b273a1c4ce5035dde07d9c73cae5"
last_verification_result: pass
last_verified_at: "2026-12-29T17:53:05Z"
last_verified_completion_id: "ea01f35a0a97300b1aee7e63ba2b3bb6"
---

# T-403-name-non-portable-review-id-refusals Name non-portable review ids in prompt path refusals

## Description

In `taskrail-workflow-adversarial-local` the agent chose review id
`WF-evaluation-20260910a`, which fails the portable review key
`^[a-z0-9]+(?:-[a-z0-9]+)*$`. `prompt render` refused with "transient prompt
path ... is outside its REVIEW_PATH proposal subtree"
(`internal/taskrail/prompt_transient.go`), and the agent misreported a conflict
between the reported artifacts directory and the renderer. The uppercase id is
the likely cause; confirm with a probe.

Outcome: a non-portable review id is refused with a message that names it.

## Acceptance

- A proposal path whose review-id segment is not portable yields a refusal
  naming the id and the portability rule, distinct from a wrong-prefix refusal.
- The machine error code stays as specified.

## Verification Notes

- Unit tests for both refusal variants.

## Implementation Notes

- 2026-12-29T17:53:04Z: A proposal path under the right prefix now names its non-portable review id and the rule, also when the file name or depth is wrong. A wrong prefix keeps its message. Both stay path_blocked.
- 2026-12-29T17:53:05Z: verification pass id 72d7b273a1c4ce5035dde07d9c73cae5 previous none completion ea01f35a0a97300b1aee7e63ba2b3bb6
