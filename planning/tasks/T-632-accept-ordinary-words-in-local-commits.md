---
id: T-632-accept-ordinary-words-in-local-commits
title: Accept ordinary words in the commits of a local loop
status: todo
priority: high
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-30T00:29:16Z"
---

# T-632-accept-ordinary-words-in-local-commits Accept ordinary words in the commits of a local loop

## Description

Found by the T-174 gate check and reproduced with the real CLI at 11e7d29. With local storage, the
loop searches the commit message, author, and committer for the plain text `agent`, `taskrail`, and
`delegation` (`loopDeliveryMetadataTerms` in `loop_delivery.go`). `feat: add a magenta theme`,
`fix: parse the User-Agent header`, and any address at `agentic.example` end as `invalid_postflight`
with `delivery_metadata_exposed`. The reason does not name the match. With committed storage the
same commits pass.

The spec forbids invented Taskrail or agent attribution, and private planning identities and paths
in commit metadata. It does not forbid ordinary words.

Outcome: a local loop rejects private planning provenance and invented attribution, and accepts ordinary commit messages and identities.

## Acceptance

- The three examples pass, and so does a commit that uses the words in ordinary prose.
- Attribution to Taskrail or an agent, the selected task ID, and managed local paths are still refused in the subject, body, trailers, and identity, in sequential loops and parallel workers.
- The identity that Git was configured with before the run is accepted.
- The reason names the matched text and where it was found.

## Verification Notes

- Real CLI, local storage: each example, each refused kind, and a control in committed storage.

## Implementation Notes
