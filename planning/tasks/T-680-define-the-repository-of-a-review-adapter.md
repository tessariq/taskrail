---
id: T-680-define-the-repository-of-a-review-adapter
title: Define where a review adapter works and waits
status: todo
priority: medium
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-01T10:42:56Z"
---

# T-680-define-the-repository-of-a-review-adapter Define where a review adapter works and waits

## Description

From the v0.5.0 spec review (GAPS-301, ADV-303), reproduced with the real CLI and a scripted adapter. The
machine contract does not define `repository` in the adapter requests. It is the source repository for
`capabilities` and the integration clone for every other operation, and the `origin` of that clone is the
source. The contract also does not say that an adapter may wait for an approval inside a call.
`docs/loop.md` explains both.

Outcome: an author can write a working review adapter from the contract alone.

## Acceptance

- The contract defines `repository`, the working directory, where `candidate_head` is, and what `origin` names.
- It says whether and where an adapter may wait for checks and approval, and what happens to an open change when the batch ends first.

## Verification Notes

- Write an adapter from the contract only, with a bare remote and an approval that arrives after some seconds, and run a parallel loop with it.

## Implementation Notes
