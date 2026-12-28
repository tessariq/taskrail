---
id: T-601-promote-beside-a-linked-skill-directory
title: Promote a local plan beside a linked skill directory
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies:
    - T-595-upgrade-beside-a-linked-skill-directory
updated_at: "2026-12-28T16:02:30Z"
---

# T-601-promote-beside-a-linked-skill-directory Promote a local plan beside a linked skill directory

## Description

Found on Linux with the real CLI while working on T-595. In local storage, `local promote`
refuses beside a link on the way to the skills, such as `.claude/skills` to
`../.agents/skills`, also without `--with-skills` and also if no skills are installed.
`local status` then reports `promotion_ready: false`. The refusal prints steps that work,
but this promotion changes no skill, so the user should not have to replace the link for it.

On Linux and macOS, a file in place of `.claude` or `.claude/skills` stops the promotion
too, with only `not a directory`. Nothing is lost in either case.

Outcome: a promotion without `--with-skills` works beside a link or a file in place of a skill directory.

## Acceptance

- `local promote` and `local promote --apply` succeed beside a link at `.claude`, at either `skills` directory, and at one skill, and leave the link and the skills unchanged.
- The same holds for a file in place of `.claude` or `.claude/skills`.
- `local status` agrees with the preview.
- `local promote --with-skills` still refuses with the steps from T-595.

## Verification Notes

- Real CLI: a local plan with and without skills, beside each link and file; compare the skills and `git status` before and after.

## Implementation Notes
