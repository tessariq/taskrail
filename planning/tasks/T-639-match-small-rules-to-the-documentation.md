---
id: T-639-match-small-rules-to-the-documentation
title: Match small command rules to the documentation
status: todo
priority: low
spec_ref: specs/v0.5.0.md#goals
dependencies: []
updated_at: "2026-12-30T00:29:26Z"
---

# T-639-match-small-rules-to-the-documentation Match small command rules to the documentation

## Description

Found by the T-174 gate check with the real CLI at 630fe72f. Small cases where a command is stricter
or looser than the documentation:

- `validate` accepts a `spec_ref` that starts with `./specs/`, and `stats --active-spec` then ignores the task.
- `task dependency remove` refuses an edge to a missing task.
- `task release` refuses after a title edit until `repair` ran.
- `init --with-skills --force` drops metadata that the user added to a skill. A backup stays.
- `review show` refuses skill-evaluation reports.
- A reviewed decomposition refuses `same-context`, although the spec allows a labeled fallback.
- The refusal of a legacy `AUTONOMY.tsv` says to remove the file and record the policy, but recording is refused until the upgrade is done. `validate` has the right text.

None of them loses work. Split this task before it starts if the cases do not share one change.

Outcome: each command does what the documentation says, or the documentation states the limit.

## Acceptance

- Each case above gives the documented result.

## Verification Notes

- Real CLI: repeat each case with a control.

## Implementation Notes
