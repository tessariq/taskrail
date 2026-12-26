---
id: T-522-keep-published-reviews-exact-in-crlf-checkouts
title: Read published reviews after a checkout converts line endings
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#workflow-adversarial-review-memory
dependencies: []
updated_at: "2026-12-26T08:51:55Z"
---

# T-522-keep-published-reviews-exact-in-crlf-checkouts Read published reviews after a checkout converts line endings

## Description

Gap, reproduced on Linux with the real CLI and `core.autocrlf=true` while working on
T-504; older than that task. When Git writes a committed `INDEX.json` again, for
example in a fresh clone or after a branch switch, the file gets CRLF line endings.
`git status`, `validate`, `review show`, and `prompt render` report no problem, but
every later `review publish --type workflow` refuses with `invalid_proposal: decode
workflow memory: workflow index is not canonically encoded`.

This affects committed storage in repositories without a line-ending rule, mainly on
Windows, where Git often converts by default. No data is lost, but the user cannot
publish another workflow review and the message does not name the cause. Until this
is fixed, `planning/reviews/** -text` in `.gitattributes` before the first review
avoids it. After the failure, commit that rule alone, then delete the review files and
check them out again. Local storage is not affected. Other published reviews are also bound by
exact bytes; whether their readers fail the same way was not tested.

Decision for v0.5.0: Taskrail does not change `.gitattributes` and does not accept
converted bytes, because both would need a design for reviews that were published with
CRLF. It explains the problem instead. Writing the rule automatically stays open for a
later version.

Outcome: a user whose checkout converted a published review learns the cause and the
exact fix from the refusal, and can avoid the problem by following the documentation.

## Acceptance

- When a published workflow memory, spec review, or decomposition is refused only because its line endings were converted, the message names the file, the converted line endings, and the `.gitattributes` rule for the configured planning directory.
- Following the printed or documented steps makes the refused command work, with no other change to the review.
- Files that were changed in any other way get no such advice and are still refused.
- `docs/commands.md` and the packaged skills that publish reviews name the rule before the first publication.

## Verification Notes

- Real CLI on Linux with `core.autocrlf=true`: publish and commit each review type, delete and check out the files, run the command that reads them, then follow the printed steps.

## Implementation Notes
