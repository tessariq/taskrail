---
id: T-581-notice-reincluded-plans-with-an-old-git
title: Notice a rule that shows a local plan again with Git before 2.25.2
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-28T01:43:00Z"
---

# T-581-notice-reincluded-plans-with-an-old-git Notice a rule that shows a local plan again with Git before 2.25.2

## Description

Found while testing old Git versions for T-572. Before Git 2.25.2, `git check-ignore -q`
exits 0 for a path whose last matching rule re-includes it, such as
`!.taskrail/config.yml`. Taskrail reads that as "ignored".

With Git 2.25.1, which Ubuntu 20.04 ships, `init --local` then accepts a plan whose marker
Git shows, and `git add -A` stages it. `local status` reports no violation. With 2.25.2 and
later, `init --local` refuses with "not effectively ignored" and rolls back. A loop is not
affected: it refuses the worktree as not clean. `docs/commands.md` names 2.25.2 as the
version to use for local plans.

`localSkillGitIgnores` already reads the verbose output and recognizes a re-including rule.
The other `check-ignore -q` calls, for the plan, prompts, and review proposals, do not.

Outcome: Taskrail judges a re-including rule alike with every Git version it supports.

## Acceptance

- With Git 2.25.1, `init --local` refuses beside a later rule that shows its marker again, and
  changes nothing. `local status` reports the violation for an existing plan.
- The checks of prompt and review proposal paths judge such a rule the same way.
- Results with a current Git do not change.
- The sentence about Git 2.25.2 in `README.md` and `docs/commands.md` is removed or corrected.

## Verification Notes

- Real CLI with Git 2.25.1, 2.25.2, and a current one: `.gitignore` with `.taskrail/`,
  `!.taskrail/`, and `!.taskrail/config.yml`, then `init --local`; and the rule appended to
  `.git/info/exclude` of an existing plan, then `local status`.

## Implementation Notes
