---
id: T-629-correct-small-findings-of-the-last-gate-tasks
title: Correct small findings of the last gate tasks
status: todo
priority: low
spec_ref: specs/v0.5.0.md#goals
dependencies: []
updated_at: "2026-12-29T18:51:20Z"
---

# T-629-correct-small-findings-of-the-last-gate-tasks Correct small findings of the last gate tasks

## Description

Found while the last tasks of the v0.5.0 gate were implemented. None of these loses work:

- `import --apply` refuses an existing spec with "replace dependencies on their keys with their task IDs". The documentation says "complete IDs" since T-422 (`import_apply.go`).
- `review publish --proposal` with a review id that is not portable says "proposal is outside the review proposal root". T-403 fixed the same message in `prompt render`. `reviewProposalPath` in `review_publish.go` checks prefix, id, and depth in one condition; `readPublishedDecomposition` in `import_reviewed.go` may do the same.
- No test pins the code `invalid_status` of `start` for a completed or blocked task. `TestStartErrorPaths` only checks that an error occurs.
- A failed layout 2 upgrade that rolls back leaves up to 8 empty skill directories, or 17 if the project had no skills. The next apply works. `init --local` already cleans up.
- A named pipe at or beside a `SKILL.md` makes `init` hang until it is killed. Nothing is written.
- A rename of the active task that is killed after `STATE.md` is written leaves the new ID in `next_action`. `repair --apply` corrects only `current_task`; the next `next` corrects the rest. Since T-459.
- `docs/migration.md` says that a deleted packaged skill comes back with every `init --with-skills`. In local storage, `init --with-skills --force` refuses with "is not safe to refresh" (T-562).
- Comments about the publication order are wrong. `rename.go` says that the rename publishes with no-clobber, but its candidate does not set it. The comments on `plan` and `publish` in `internal/repotx/commit.go` ignore that `publicationPlan` reorders by priority. Found by T-630.

Outcome: each case has the right message, comment, test, or cleanup.

## Acceptance

- Both messages name the real problem, and their error codes stay.
- `TestStartErrorPaths` asserts the code.
- A rolled-back upgrade leaves no empty directory that it created, unless a transaction is retained.
- `init` refuses a named pipe and names it.
- After the killed rename, `repair --apply` leaves no ID of a task that does not exist in `next_action`.
- `docs/migration.md` is right for local storage.

## Verification Notes

- Repeat each case with the real CLI, except the test gap.

## Implementation Notes
