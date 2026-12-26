---
id: T-504-publish-workflow-reviews-from-the-skill
title: Publish workflow reviews by following the packaged skill
status: todo
priority: high
spec_ref: specs/v0.5.0.md#workflow-adversarial-review-memory
dependencies: []
updated_at: "2026-12-26T03:25:24Z"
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
