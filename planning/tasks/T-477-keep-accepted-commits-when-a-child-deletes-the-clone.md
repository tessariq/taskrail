---
id: T-477-keep-accepted-commits-when-a-child-deletes-the-clone
title: Keep accepted commits when a child deletes the clone
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#parallel-isolated-clone-batches
dependencies: []
updated_at: "2026-12-24T11:01:51Z"
---

# T-477-keep-accepted-commits-when-a-child-deletes-the-clone Keep accepted commits when a child deletes the clone

## Description

Bug, reproduced at 06ef564 and with T-462 by independent review. If a conflict
child deletes the `.git` directory of the integration clone, the batch stops, but
an earlier accepted candidate's commit is then in no repository. The retained
integration clone has lost it, and the default `--keep-workspaces failure` has
deleted the accepted worker's clone. T-462 keeps an untouched internal copy that
still holds the commit when the batch stops, but cleanup deletes it.

T-469 decides whether accepted worker clones are retained. Its answer may make
this unnecessary, so settle it first.

Outcome: after a batch stops, every accepted but unpublished commit is in a
retained workspace under `failure` and `always`, whatever a child did to the
integration clone.

## Acceptance

- After a conflict child deletes or damages the integration clone's `.git`, each accepted commit is reachable in a workspace that the result reports.
- `never` still removes every workspace.
- The batch still stops without publication and gives the reason.

## Verification Notes

- Integration test with one accepted candidate and a conflict child that removes `.git`, under each retention policy.

## Implementation Notes
