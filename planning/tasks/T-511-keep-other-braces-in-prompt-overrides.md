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

Outcome: a replacement may contain other double braces, such as workflow expressions.

## Acceptance

- Text in braces that does not match the token grammar is rendered unchanged.
- An unknown token that matches the grammar is still refused.
- `prompt show` and `prompt render` agree on which replacements are valid.

## Verification Notes

- Render replacements with each example, an unknown token, and a declared token.

## Implementation Notes
