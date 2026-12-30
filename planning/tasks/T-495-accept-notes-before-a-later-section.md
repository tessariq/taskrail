---
id: T-495-accept-notes-before-a-later-section
title: Accept lifecycle notes when a section follows Implementation Notes
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-492-keep-note-text-from-breaking-the-task-file
updated_at: "2026-12-25T16:11:30Z"
---

# T-495-accept-notes-before-a-later-section Accept lifecycle notes when a section follows Implementation Notes

## Description

Bug, reproduced on Linux with the real CLI while reviewing T-492; older than that
task. A loop rejects finished work with `selected_task_mutation` although the child
only ran `complete --note plain` and `verify`, when the task file

- has a level 1 or 2 heading after `## Implementation Notes`, such as a
  `## References` section that a person added, or a `## Result` heading in a note
  that an older Taskrail version wrote, or
- spells the heading in another valid Markdown form, such as
  `## Implementation Notes ##`. The writer does not recognize it and adds a second
  section.

The writers append a note at the end of the file, while the loop lets only a last
Implementation Notes section grow. The child's commit stays on the branch, but the
loop stops and does not count the task as delivered. New task files from Taskrail
end with Implementation Notes and are not affected.
The T-174 gate check found another effect of a later section: if an earlier verification failed,
`complete` can leave a plan that `validate` rejects until the next passing `verify`.

Outcome: a note that the CLI writes never makes the loop reject the task, wherever
the Implementation Notes section is and however its heading is spelled.

## Acceptance

- A one-task loop whose child completes with a plain note ends as `completed_pass` for a task file with a later section, and for each valid spelling of the heading.
- A heading or contract section that a child adds or edits by hand is still `selected_task_mutation` in these files.
- `complete` after a failed verification leaves a valid plan in these files.
- A task file that ends with a standard Implementation Notes section gets the same bytes as before.

## Verification Notes

- Loop integrity table over the two file shapes and hand edits, plus one real one-task loop per shape before and after the fix.

## Implementation Notes
