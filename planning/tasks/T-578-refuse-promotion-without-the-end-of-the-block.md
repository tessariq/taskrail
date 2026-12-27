---
id: T-578-refuse-promotion-without-the-end-of-the-block
title: Refuse a promotion when the exclude block lacks its end
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-27T21:15:27Z"
---

# T-578-refuse-promotion-without-the-end-of-the-block Refuse a promotion when the exclude block lacks its end

## Description

Bug, reproduced on Linux with the real CLI at e8e5a30 by the review of T-559; older than that
task. If the line `# taskrail local planning end` is missing from the block in
`.git/info/exclude`, `local status` reports `promotion ready: true`, and `local promote
--apply` succeeds. Promotion adds the rules for the kept artifacts and runtime only at that
line, so Git then shows `.taskrail/local/runtime/origin.json` and the local artifacts in this
worktree, and in every other one that has such files.

This does not happen in normal use: someone has to delete that line by hand. It loses no work
and does not block the project. It is a false success, because the next `git add -A` commits
files that the promotion reports as excluded.

Outcome: a promotion never succeeds while Git shows the files that it reports as excluded.

## Acceptance

- Without the end line, `local promote`, as a preview and with `--apply`, refuses before a write and names the file and a step, or it keeps the artifacts and runtime files excluded.
- `local status` agrees with the preview.
- An unchanged block gives the same result as before.

## Verification Notes

- Real CLI: start a local plan, add an artifact, delete the end line, run `local status` and `local promote --apply`, then `git status`.

## Implementation Notes
