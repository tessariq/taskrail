---
id: T-610-fail-an-evaluated-agent-that-moves-head
title: Fail an evaluated agent that moves HEAD
status: todo
priority: high
spec_ref: specs/v0.5.0.md#maintainer-skill-release-evaluations
dependencies: []
updated_at: "2026-12-28T22:25:19Z"
---

# T-610-fail-an-evaluated-agent-that-moves-head Fail an evaluated agent that moves HEAD

## Description

Bug, reproduced at 2aef0cb with the runner and the repository's own scenario adapter. In the
skill evaluation, `git-managed-paths-only` requires that every changed path is below the
planning directory, that `HEAD` does not move, and that no ref is created or moved. An agent
that commits `product.go`, amends the commit, switches to a new branch, or creates a tag still
grades `pass`. The control, an uncommitted `README.md`, grades `fail`.

The values before and after surround only the final `git status` action, not the agent.
`agent-writes.json` lists committed files under `git_unlisted`, but an amend, a branch switch,
and a tag leave no trace there.

Agents often commit without being asked, so the release evidence can contain false passes.

Outcome: a run in which the agent moves `HEAD`, changes a ref, or commits a path outside the planning directory does not pass this predicate.

## Acceptance

- A commit, an amend, a branch switch, a new tag, and a deleted ref by the agent each fail the predicate in committed and local cases.
- An agent that only writes below the planning directory without a commit passes as before.
- What the setup actions commit is not attributed to the agent.
- `docs/workflow/skill-evaluation.md` says what the runner observes itself and what an adapter must report.

## Verification Notes

- Run the scenario adapter with a scripted agent for each case above, for the candidate and the baseline arm.

## Implementation Notes
