---
id: T-625-report-every-skill-obstacle-in-the-preview
title: Report every skill obstacle in the upgrade preview
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#layout-compatibility-and-upgrade
dependencies: []
updated_at: "2026-12-29T18:51:16Z"
---

# T-625-report-every-skill-obstacle-in-the-preview Report every skill obstacle in the upgrade preview

## Description

Found by the review of T-619. The preview of the layout 2 upgrade succeeds, but the apply refuses,
if a skill directory holds one of these:

- a name that differs only in case, such as `skill.md` or `Taskrail-Loop/`;
- a link or a hard-linked file beside `SKILL.md`;
- a directory that is read-only.

`skill.md` and a read-only directory fail only after writes, which roll back. All files are
restored. The link and read-only cases exist since before T-619, which extends them to the
directories of new skills.

If a `SKILL.md` of the user without a version stamp is in the way, the refusal names the file but no
next step. The refusals for other obstacles say to move the file away.

A possible fix: compare siblings without case in `skillObstacles.inspect`, and run
`durabletx.Check` in the preview.

Outcome: the preview names every obstacle that stops the apply.

## Acceptance

- For each case, preview and apply refuse before any write and name the path.
- Each refusal says what to do next.
- An upgrade without obstacles still works beside files of the user in a skill directory.

## Verification Notes

- Real CLI: upgrade a v0.4.0 project with each obstacle, in an old and in a new skill directory.

## Implementation Notes
