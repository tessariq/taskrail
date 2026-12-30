---
id: T-511-keep-other-braces-in-prompt-overrides
title: Keep other double braces in prompt replacements
status: todo
priority: low
spec_ref: specs/v0.5.0.md#workflow-prompt-catalog-and-overrides
dependencies: []
updated_at: "2026-12-26T03:25:33Z"
---

# T-511-keep-other-braces-in-prompt-overrides Keep other double braces in prompt replacements

## Description

Bug, reported at 13417a4 by the final acceptance check. A prompt replacement that
contains `{{ no }}`, `{{name}}` or `${{ github.sha }}` passes `prompt show` but
`prompt render` refuses it as malformed. The spec defines a token as `{{NAME}}` with
upper-case letters, digits and underscores, and says that other braces are literal.
A second gap, found by the T-174 gate check: a replacement with an unknown token such as `{{NOPE}}` is
shown as valid by `prompt list` and `prompt show`, and a review can be published with it. Only
`prompt render` refuses it.

Outcome: a replacement may contain other double braces, such as workflow expressions.

## Acceptance

- Text in braces that does not match the token grammar is rendered unchanged.
- An unknown token that matches the grammar is still refused.
- Review publication refuses a replacement that `prompt render` refuses.
- `prompt list`, `prompt show`, and `prompt render` agree on which replacements are valid.

## Verification Notes

- Render replacements with each example, an unknown token, and a declared token.

## Implementation Notes
