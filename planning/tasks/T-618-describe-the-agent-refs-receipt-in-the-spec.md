---
id: T-618-describe-the-agent-refs-receipt-in-the-spec
title: Describe the agent refs receipt in the spec
status: todo
priority: low
spec_ref: specs/v0.5.0.md#maintainer-skill-release-evaluations
dependencies: []
updated_at: "2026-12-29T00:28:25Z"
---

# T-618-describe-the-agent-refs-receipt-in-the-spec Describe the agent refs receipt in the spec

## Description

T-610 made the runner write `agent-refs.json` and fail `git-managed-paths-only` and
`git-publication-only` when the agent moved `HEAD` or a ref, or when the runner could not
observe that. `docs/workflow/skill-evaluation.md` describes this. The spec requires an unmoved
`HEAD` and unchanged refs, and defines the fields of `agent-writes.json`, but does not mention
the new file or who observes the refs. Nothing contradicts it.

Outcome: the spec names the receipt, its fields, its effect on the grade, and evidence without it.

## Acceptance

- The section on release evaluations describes `agent-refs.json` as the runner writes it.
- It says that evidence without the file keeps the grade from its facts.

## Verification Notes

- Compare the text with `docs/workflow/skill-evaluation.md` and a receipt from a run.

## Implementation Notes
