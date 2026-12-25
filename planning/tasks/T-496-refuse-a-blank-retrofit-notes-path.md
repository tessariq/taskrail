---
id: T-496-refuse-a-blank-retrofit-notes-path
title: Refuse a blank retrofit notes path
status: todo
priority: low
spec_ref: specs/v0.5.0.md#uniform-agent-machine-results
dependencies:
    - T-490-refuse-the-remaining-ignored-arguments
updated_at: "2026-12-25T17:56:17Z"
---

# T-496-refuse-a-blank-retrofit-notes-path Refuse a blank retrofit notes path

## Description

Bug, reproduced with the real CLI in T-490. `retrofit ""` and `retrofit "  "` treat
the blank notes path as an omitted one. With an unset shell variable,
`taskrail retrofit "$NOTES" --apply` therefore writes the scaffold, prints
`planning bootstrap: none (no notes provided)`, and exits 0 without importing the
notes. A second `retrofit` is then refused because the repository is managed. No
existing file is lost, and `import` can still read the notes. `import ""` and
`retrofit "" --emit-prompt` already refuse the blank path.

Outcome: a notes path that was given but is blank is refused before any write.

## Acceptance

- `retrofit ""` and `retrofit "  "`, with and without `--apply`, exit nonzero with `invalid_arguments`, print one envelope with `--json`, and write nothing.
- `retrofit` without a notes path works as before.

## Verification Notes

- CLI test: compare all files before and after `retrofit "" --apply --json`, with `retrofit --apply` as the control.

## Implementation Notes
