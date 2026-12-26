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

Outcome: a published review stays usable when a checkout converts line endings.

This needs a decision first: Taskrail can write a `.gitattributes` rule at `init`, or
read committed reviews from the `HEAD` tree, or accept converted line endings.

## Acceptance

- With `core.autocrlf=true`, a second workflow review publishes after the first one was committed and checked out again.
- A published spec review and a published decomposition remain usable after the same checkout, or refuse with a message that names the line endings.
- Published files that were changed in any other way are still refused.

## Verification Notes

- Real CLI on Linux with `core.autocrlf=true`: publish and commit a review, delete and check out the files, then publish or import again.

## Implementation Notes
