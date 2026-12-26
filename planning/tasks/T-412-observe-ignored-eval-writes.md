---
id: T-412-observe-ignored-eval-writes
title: Record local-storage and ignored writes in skill-eval facts
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#maintainer-skill-release-evaluations
dependencies: []
updated_at: "2026-12-26T01:32:51Z"
completion_id: "0c42d11fd3df92ffa7839d3dce72b442"
last_verification_id: "05ab369b1aec47729ea5042052aab645"
last_verification_result: pass
last_verified_at: "2026-12-26T01:32:51Z"
last_verified_completion_id: "0c42d11fd3df92ffa7839d3dce72b442"
---

# T-412-observe-ignored-eval-writes Record local-storage and ignored writes in skill-eval facts

## Description

Skill-eval facts record `storage_paths` as empty for every action, including
local cases that wrote tasks, verify artifacts, and review proposals under
local storage, so `git-managed-paths-only` passes trivially there. Writes to
ignored locations (a self-ignoring `planning/.gitignore`, `.git/info/exclude`
edits) are invisible to grading, and agent scratch under `planning/` is
indistinguishable from CLI output. In session v050-final-20260910t103851z these
were caught only by transcript review.

Outcome: facts record local-storage and ignored-path writes, so human review is
not the only check.

## Acceptance

- Facts capture the CLI-reported storage root before and after the agent, and
  changes to ignored paths.
- A predicate or report field surfaces edits to `.git/info/exclude` or new
  ignore files.

## Verification Notes

- Runner tests with a synthetic arm exercising each write kind.

## Implementation Notes

- 2026-12-26T01:32:51Z: The runner now compares each arm's repository just before and after the agent and writes agent-writes.json to the raw tree: storage roots from taskrail status --json, created, changed, and deleted paths, ignore-rule edits, and paths Git does not list. It is evidence for the reviewer, not a predicate, because Taskrail writes local storage and .git/info/exclude itself. Command facts, case files, the stage, and the report keep their format, so older evidence stays adoptable and a missing receipt means not observed.
- 2026-12-26T01:32:51Z: verification pass id 05ab369b1aec47729ea5042052aab645 previous none completion 0c42d11fd3df92ffa7839d3dce72b442
