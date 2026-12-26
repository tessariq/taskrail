---
id: T-504-publish-workflow-reviews-from-the-skill
title: Publish workflow reviews by following the packaged skill
status: completed
priority: high
spec_ref: specs/v0.5.0.md#workflow-adversarial-review-memory
dependencies: []
updated_at: "2026-12-26T09:14:35Z"
completion_id: "3664fcb7549ef7a05bae009b5c9d2e9f"
last_verification_id: "4a0db1c6b43e2f771ce782cc56741a07"
last_verification_result: pass
last_verified_at: "2026-12-26T09:14:35Z"
last_verified_completion_id: "3664fcb7549ef7a05bae009b5c9d2e9f"
---

# T-504-publish-workflow-reviews-from-the-skill Publish workflow reviews by following the packaged skill

## Description

Bug, reproduced at 13417a4 by the final acceptance check. The packaged
`taskrail-workflow-adversarial` skill cannot be followed to the end:

- In local storage, `review publish --type workflow` always returns `source_changed`, because it reads the selected spec from the Git tree, where a local spec never is.
- The spec declares `--proposal <dir>` for this type. The binary refuses that flag and wants `--review <file>`, as the skill says.
- The skill excludes only `planning/reviews/workflow-adversarial/` from the product digest, while the binary excludes all of `planning/reviews/`. Once any other review is committed, the digest from the skill is refused.

Decisions: `--proposal <dir>` as in the spec replaces `--review`, because v0.5.0 is
not released. The product digest excludes the complete `planning/reviews/` subtree,
so that publishing another review does not make a product claim stale; the skill
follows, and the spec names the subtree. In local storage the selected spec is read
through active storage. The product digest still comes from the `HEAD` tree.

Outcome: a workflow review can be published by following the packaged skill in both
storage modes.

## Acceptance

- The commands and the digest recipe in the packaged skill publish a first and a second report in both storage modes, also when other reviews are committed.
- In local storage, a spec changed since the report is refused as `source_changed`, and no published file contains a physical local path.
- Spec, skill, help, and `docs/commands.md` name the same flags and the same excluded subtree.
- In committed storage the spec is still bound to the `HEAD` tree.

## Verification Notes

- Real CLI: run the recipe from the skill text, with a digest computed outside Taskrail, in both modes; a changed spec, a changed product file, and a moved `HEAD` as negative cases.

## Implementation Notes

- Recovery in local storage trusts the spec digest in the journaled report. No Git tree keeps the reviewed local spec, and an edit after the interruption must not block recovery.
- The publisher checks `HEAD`, spec, memory, and destination again directly before it writes the journal, because an edit of a local spec is not visible to Git.
- In committed storage the skill hashes the `HEAD` blob of the spec, because a checkout can convert line endings. T-522 covers the same problem for the published index.
- `INDEX.json` no longer counts as file evidence, because it is not immutable.
- T-523 covers the missing recheck of proposal, prompt, and configuration.
- 2026-12-26T09:14:35Z: Publication takes --proposal, reads a local spec through active storage, and matches the digest recipe of the packaged skill. Follow-ups: T-522 and T-523.
- 2026-12-26T09:14:35Z: verification pass id 4a0db1c6b43e2f771ce782cc56741a07 previous none completion 3664fcb7549ef7a05bae009b5c9d2e9f
