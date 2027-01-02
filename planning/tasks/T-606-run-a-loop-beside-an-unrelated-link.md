---
id: T-606-run-a-loop-beside-an-unrelated-link
title: Run a loop beside an unrelated link
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-28T20:48:25Z"
---

# T-606-run-a-loop-beside-an-unrelated-link Run a loop beside an unrelated link

## Description

Bug, reproduced at 885b43a on Linux with the real CLI; the same at a9bd66f. A loop, also its
dry run, refuses a project in which `specs/` or `planning/` holds a link that `validate`
accepts, such as `specs/notes.md -> ../docs.md`, a linked `planning/NOTES.md`, a linked
`planning/artifacts`, or a link inside `planning/artifacts/`. The message is
`inspect loop input directory specs: filesystem snapshot conflict: entry "notes.md" changed while inspecting`.
Nothing changed, a retry never helps, and no step is named.

No child runs and nothing is lost. Other commands work, and so does the loop once a copy
replaces the link.

Outcome: a loop runs beside such a link, or refuses with the cause and a step.

## Acceptance

- For a link to a file, a linked directory, and a link in local storage, the loop either runs and never publishes through the link, or names the link and a step that works.
- `docs/migration.md` and `docs/loop.md` say which links stop a loop.

## Verification Notes

- Real CLI: a valid project with `specs/notes.md` as a link; sequential, parallel, and `--dry-run`.

## Implementation Notes
