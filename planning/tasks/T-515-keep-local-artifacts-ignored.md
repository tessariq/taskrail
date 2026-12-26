---
id: T-515-keep-local-artifacts-ignored
title: Keep local artifacts ignored after promotion
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T04:39:48Z"
---

# T-515-keep-local-artifacts-ignored Keep local artifacts ignored after promotion

## Description

Bug, reproduced at 5841f22 while working on T-502. Before a promotion, the rule
`.taskrail/local/` hides all local files. Promotion narrows it to the artifacts and
runtime directories in `.git/info/exclude`, which an unanchored `!artifacts/` in the
repository's `.gitignore` overrides. Local evidence and skill backups then appear in
`git status`, and `git add -A` commits them. Repositories without such a rule are not
affected. T-509 covers the committed `planning/artifacts/` directory, not this one.

Outcome: promotion never exposes retained local artifacts to Git.

## Acceptance

- With `!artifacts/` in `.gitignore`, retained local artifacts stay ignored after promotion, or promotion refuses before writing and names the rule.
- Promotion does not change the adopter's `.gitignore` rules to achieve this.

## Verification Notes

- Real CLI: promote with evidence present, with and without the rule, then read `git status -uall`.

## Implementation Notes
