---
id: T-539-name-a-crlf-spec-before-a-review-binds-it
title: Name a CRLF spec before a review binds it
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#safe-review-artifact-publication
dependencies: []
updated_at: "2026-12-26T22:01:52Z"
---

# T-539-name-a-crlf-spec-before-a-review-binds-it Name a CRLF spec before a review binds it

## Description

Limit, reproduced on Linux with the real CLI while working on T-522; older than that task.
In a checkout with `core.autocrlf=true` and no line-ending rule, the spec has CRLF line
endings while Git holds LF. A spec review and a decomposition made there bind the digest
of the CRLF spec, and `review publish` accepts both. In a checkout with LF, for example
on Linux, the import of that decomposition refuses with `post-spec review manifest does
not bind selected spec exact bytes`. The message does not name the cause. The same
happens on the first machine once a rule such as `specs/** -text` restores the LF spec.
The steps that T-522 prints for another review can also do that, because their `specs`
rule covers every spec.

This happens in normal use, mainly on Windows, when the rule from `docs/commands.md` is
missing. It loses no work and reports no false success. It blocks the import on the
other machine until the review is made again. The import still works in a checkout whose
spec has CRLF.

T-522 left this open on purpose: accepting converted bytes needs a decision about
reviews that already bind a CRLF spec.

Outcome: a user learns before publication that the review binds a converted spec, or can
import that review on another machine, and a refusal names the cause.

## Acceptance

- Publishing a spec review or decomposition whose spec differs from the committed spec only in line endings names that and the rule that prevents it, or the review stays importable in an LF checkout.
- An import that is refused only because the review binds the CRLF form of the spec names this cause.
- A spec that differs in any other way is still refused, and existing reviews stay readable.

## Verification Notes

- Real CLI: publish a spec review and a decomposition in a clone with `core.autocrlf=true`, commit them, and import the decomposition in a clone with LF.

## Implementation Notes
