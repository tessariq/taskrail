---
id: T-635-finish-the-user-texts-for-v0-5-0
title: Finish the user texts for v0.5.0
status: completed
priority: high
spec_ref: specs/v0.5.0.md#goals
dependencies:
    - T-615-refuse-a-new-file-that-a-child-excludes
    - T-626-complete-the-loop-help-and-skill
    - T-631-name-the-loop-executable-in-the-prompt
    - T-632-accept-ordinary-words-in-local-commits
    - T-633-refuse-an-open-code-fence-in-a-task
    - T-634-complete-the-built-in-prompts-and-skills
    - T-641-quote-the-taskrail-command-in-the-skills
updated_at: "2026-12-31T18:26:42Z"
completion_id: "a444438b1fa4b8445e0dddf2f6e68556"
last_verification_id: "df05340fe2d5a90dfeeb216bbafab303"
last_verification_result: pass
last_verified_at: "2026-12-31T18:26:42Z"
last_verified_completion_id: "a444438b1fa4b8445e0dddf2f6e68556"
---

# T-635-finish-the-user-texts-for-v0-5-0 Finish the user texts for v0.5.0

## Description

Found by the T-174 gate check. The user texts must be final before the skill evaluation, because it
binds them. The maintainer decided on 2026-12-30 to document three limits instead of fixing them in v0.5.0.

Limits to document:

- A conflict child of a parallel loop can drop or change a product file that had no conflict. The batch still reports `batch_pass`. Only the caller's check protects against that.
- A text import can leave the plan invalid and still print success (T-573). Run `validate` afterwards.
- `init` succeeds although Git ignores the plan, so a clone lacks it (T-543).

Gaps to close:

- Nothing says plainly that `git clean -x` deletes a local plan, which the spec requires.
- `README.md` does not say how to start a local plan and names v0.4.0 as the current version.
- `stats --active-spec` is missing from `README.md` and `docs/`.
- `import --help` announces a model adapter.
- `CHANGELOG.md` has no `v0.5.0` section. It lacks the new `verify` warning, `review show`, and the experimental label of parallel loops and review delivery. "Unreleased" has over 1,000 lines, against the rule of one to two lines per entry.

Outcome: a user learns from the README, the documentation, and the release notes what v0.5.0 does and where its limits are.

## Acceptance

- Each limit above is stated where a user of that command reads, with the step that avoids the problem.
- Each gap above is closed, and every command in a changed text works as printed.
- `scripts/check-changelog-version.sh v0.5.0` passes, and the section follows `docs/workflow/changelog.md` without losing a user-visible change.
- Texts do not claim that v0.5.0 is published before it is tagged.

## Verification Notes

- Follow the README and each changed passage literally with the real CLI.
- Compare the shortened changelog with the old entries, change by change.

## Implementation Notes

- 2026-12-31T18:26:42Z: README, changelog, docs, import help, and the loop skill state the three limits with a step for each, and all listed gaps are closed. The v0.5.0 changelog section replaces 228 Unreleased entries: 94 kept or merged, 134 dropped with a reason, mostly fixes to features that no release had.
- 2026-12-31T18:26:42Z: verification pass id df05340fe2d5a90dfeeb216bbafab303 previous none completion a444438b1fa4b8445e0dddf2f6e68556
