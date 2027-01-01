---
id: T-674-check-commits-for-traces-of-a-local-plan
title: Check commits for traces of a local plan
status: todo
priority: low
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:14:21Z"
---

# T-674-check-commits-for-traces-of-a-local-plan Check commits for traces of a local plan

## Description

Idea from the v0.5.0 spec review (ADDS-204). A loop refuses a commit whose message reveals a local
plan. A commit made by hand or by an agent outside a loop gets no such check.

Outcome: a user can check existing commits for traces of a local plan before a push.

## Acceptance

- A read-only command runs the check of the loop on a range of commits and names each finding. It blocks nothing by itself.
- Its help states that it knows only common forms.

## Verification Notes

- Real CLI: a range with and without a task ID in a message, with a local and a committed plan.

## Implementation Notes
