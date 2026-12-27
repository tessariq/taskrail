---
id: T-555-never-replace-a-spec-on-import
title: Never replace an existing spec on import
status: completed
priority: high
spec_ref: specs/v0.5.0.md#adversarial-spec-to-task-decomposition
dependencies: []
updated_at: "2026-12-27T13:40:38Z"
completion_id: "54c6c66fdba27f9998ab8425201bde62"
last_verification_id: "a5efa530f452d306726a891698d480e7"
last_verification_result: pass
last_verified_at: "2026-12-27T13:40:38Z"
last_verified_completion_id: "54c6c66fdba27f9998ab8425201bde62"
---

# T-555-never-replace-a-spec-on-import Never replace an existing spec on import

## Description

Bug, reproduced twice on Linux with the real CLI at e8ee27a by the acceptance check; v0.4.0 has
it too. A second `import --apply` of a v1 draft with spec sections silently replaces the spec
that the first one wrote. Hand edits are gone without a backup, and the command exits 0. If a
task refers to a heading that the user had added, `validate` fails afterwards, although apply
promises to validate the complete candidate first.

Apply treats every spec with the line "Imported by `taskrail import --apply`" as a leftover of
a failed import. T-041 introduced this when apply could stop halfway. Apply is one transaction
now, so such leftovers no longer occur.

This happens in normal use, for example when an import is retried or two notes have the same
`source`. It loses work and reports a false success.

Decision for v0.5.0: apply never replaces an existing spec. To import again, the user moves or
deletes the file first.

Outcome: importing a draft never changes a spec that already exists.

## Acceptance

- When the destination spec exists, with or without the import line, apply refuses with `destination_exists`, names the file, and writes nothing, in committed and local storage.
- A first import, also with tasks that refer to its new headings, works as before.
- The documentation says how to import the same source again.

## Verification Notes

- Real CLI in both storage modes: import, edit the spec, import again, and compare all files; then delete the spec and import again.

## Implementation Notes

- 2026-12-27T13:40:37Z: Apply refuses with destination_exists when anything has the name of the spec, before it checks the draft against the headings, and says how to continue. The spec is published without replacing a file that appears later; where hard links are missing, an exclusive create replaces the link. A killed v1 apply can still leave the spec without all tasks, or tasks without the spec; docs/commands.md says how to continue, and T-192 plans durable v1 import. Follow-up: T-573 (text output of an import that leaves the plan invalid).
- 2026-12-27T13:40:38Z: verification pass id a5efa530f452d306726a891698d480e7 previous none completion 54c6c66fdba27f9998ab8425201bde62
