---
id: T-632-accept-ordinary-words-in-local-commits
title: Accept ordinary words in the commits of a local loop
status: completed
priority: high
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-31T18:15:49Z"
completion_id: "eed655d7c6725cff31852bcee4f3baa4"
last_verification_id: "87c765576c27974e143cc59a4a0e11f7"
last_verification_result: pass
last_verified_at: "2026-12-31T18:15:49Z"
last_verified_completion_id: "eed655d7c6725cff31852bcee4f3baa4"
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

- 2026-12-31T18:15:49Z: A loop with local storage now refuses a commit that names the selected task or a plan path, credits Taskrail in a trailer or statement, or has an invented author or committer. Ordinary words and the Git identity from before the run pass. Credit to an AI tool in the message also passes, by the maintainer's decision; only credit to Taskrail stops the loop, so the word agent in the acceptance applies to the author and committer. The reason quotes the text and its place. The clause about parallel workers has nothing to run, because a parallel loop refuses local storage before any worker starts.
- 2026-12-31T18:15:49Z: verification pass id 87c765576c27974e143cc59a4a0e11f7 previous none completion eed655d7c6725cff31852bcee4f3baa4
