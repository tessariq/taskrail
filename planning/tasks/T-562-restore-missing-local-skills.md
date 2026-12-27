---
id: T-562-restore-missing-local-skills
title: Restore missing skills in a local refresh
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-27T08:26:27Z"
---

# T-562-restore-missing-local-skills Restore missing skills in a local refresh

## Description

Found at e8ee27a on Linux by the acceptance check with the real CLI. Three problems of skills in local storage:

- After one skill copy was deleted, `init --with-skills --force` refuses with `is not safe to refresh`. Committed storage restores the file.
- A local plan that was started without skills cannot get them later. `init --with-skills` says to use `--force`, which then refuses. The spec may intend the limit, but no message explains it.
- After a promotion without skills, the same refresh reports `skill_exclusions: []` although the exclude file still has all entries.

The plan keeps working and nothing is lost. A later release that adds a packaged skill may meet
the first refusal too; this was not tested.

Outcome: a local skill refresh restores missing copies and reports the exclusions that exist.

## Acceptance

- A forced refresh restores a missing managed copy and still refuses content that the user owns.
- A plan without skills can get them, or the refusal says that it cannot and what to do.
- The refresh reports every exclusion that it keeps.

## Verification Notes

- Real CLI: run each case, and one with a packaged skill that the installed set lacks.

## Implementation Notes
