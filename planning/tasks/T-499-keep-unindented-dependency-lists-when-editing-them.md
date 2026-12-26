---
id: T-499-keep-unindented-dependency-lists-when-editing-them
title: Keep unindented dependency lists when editing them
status: completed
priority: low
spec_ref: specs/v0.5.0.md#canonical-transition-order
dependencies:
    - T-494-keep-state-valid-when-the-last-verified-task-is
updated_at: "2026-12-26T02:59:00Z"
completion_id: "6ae402089bbba60a3ef6e7104716cf56"
last_verification_id: "58eba2af1cc74e9b799aadbf75d3e21c"
last_verification_result: pass
last_verified_at: "2026-12-26T02:59:00Z"
last_verified_completion_id: "6ae402089bbba60a3ef6e7104716cf56"
---

# T-499-keep-unindented-dependency-lists-when-editing-them Keep unindented dependency lists when editing them

## Description

Bug, reproduced on Linux with the real CLI while fixing T-494; older than that
task. YAML allows list entries without indentation:

    dependencies:
    - T-001-alpha-one

On such a task, `task dependency add` prints `validation: valid` and exits 0, but
writes the new entry with four spaces above the old one. The file no longer parses:
`yaml: line 7: did not find expected key`. Then every command that reads the tasks
fails until the file is edited by hand. The command validates its preview, not the
bytes it writes, and `dependencyFieldBounds` ends the field at the first line
without indentation.

Taskrail writes indented lists, so this needs a task written or formatted by hand.
No text is lost, but the repository is blocked after a false success.

Outcome: a dependency edit leaves a file that loads with the reported dependencies.

## Acceptance

- `task dependency add` and `remove` work on an unindented list, also with comments between its entries.
- If the bytes to publish do not load as the previewed task, the command and its dry run refuse and write nothing.
- Lists that work today keep their bytes.

## Verification Notes

- Table test over unindented, commented, quoted, and multi-line lists that loads the written file.
- Real CLI: add to and remove from an unindented list before and after the fix.

## Implementation Notes

- 2026-12-26T02:59:00Z: The dependencies field now ends where the frontmatter loads the current dependencies, so unindented lists can be edited. The dry run and the command refuse if the patched file does not load as the preview or loses a field. Edits that worked before keep their bytes. T-501 tracks comments lost when a quoted or commented entry is removed.
- 2026-12-26T02:59:00Z: verification pass id 58eba2af1cc74e9b799aadbf75d3e21c previous none completion 6ae402089bbba60a3ef6e7104716cf56
