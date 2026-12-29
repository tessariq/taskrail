---
id: T-627-stop-calling-reports-durable-context
title: Stop calling verification reports durable context
status: todo
priority: low
spec_ref: specs/v0.5.0.md#verify-lifecycle-advisory
dependencies: []
updated_at: "2026-12-29T18:51:18Z"
---

# T-627-stop-calling-reports-durable-context Stop calling verification reports durable context

## Description

Found by T-438. Four documents name verification reports as durable context, but the reports are
gitignored and a clone does not have them: `docs/workflow/agent-steering.md`,
`docs/workflow/development-workflow.md`, `docs/workflow/autonomous-contract.md`, and
`docs/workflow/human-workflow.md`. `autonomous-contract.md` also says "Run verification through
`taskrail verify`", which can suggest that `verify` runs checks.

Outcome: the workflow documents agree with "What `verify` records" in `docs/commands.md`.

## Acceptance

- No list of durable context names verification reports.
- `autonomous-contract.md` says that `verify` records a verification.

## Verification Notes

- Search `docs/workflow/` for verification reports, and check which tests pin the wording.

## Implementation Notes
