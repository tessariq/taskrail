---
id: T-670-name-the-active-spec-when-an-import-refuses
title: Name the active spec when an import refuses
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:14:17Z"
---

# T-670-name-the-active-spec-when-an-import-refuses Name the active spec when an import refuses

## Description

From the v0.5.0 spec review (ADDS-202), reproduced with the real CLI. A decomposition of a spec that
is not active can be published, but `import --apply` refuses it with "published decomposition
directory does not match selected spec version", although the command selects no version. After
`spec activate`, the same files import unchanged. The `taskrail-decompose` skill instead asks for a
new session after the activation.

Outcome: the spec, the skill, and the message state the same rule.

## Acceptance

- The refusal names the active spec, the spec of the decomposition, and `spec activate`.
- The spec and the skill say when a published decomposition can still be imported.

## Verification Notes

- Real CLI: publish a decomposition for an inactive spec, import it, activate the spec, and import it again.

## Implementation Notes
