---
id: T-617-drop-the-old-outcome-when-an-evaluation-rerun-fails
title: Drop the old outcome when an evaluation rerun fails
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#maintainer-skill-release-evaluations
dependencies: []
updated_at: "2026-12-29T00:28:25Z"
---

# T-617-drop-the-old-outcome-when-an-evaluation-rerun-fails Drop the old outcome when an evaluation rerun fails

## Description

Found in the review of T-610, and older than it. An adapter can write `facts.json` and then
return an error. If an earlier run of the same session succeeded for that arm, its
`outcome.json`, `agent-writes.json`, and `agent-refs.json` stay next to the new facts. A later
run that adopts the baseline by case ID only then combines both runs. In the reproduction, the
agent of the failed rerun moved a ref, and the adopted baseline still graded `pass`.

Adoption with a sealed stage is not affected, because it compares the raw digest. The effect is
a wrong baseline grade in release evidence, and only after a failed rerun in the same session.

Outcome: a baseline arm is never adopted from the files of two different runs.

## Acceptance

- After a rerun that yields no result but changed any file in the raw tree, adoption by case ID refuses the arm and names the reason. This includes an adapter error, an arm reported as unavailable, and an unsupported outcome.
- A failed rerun that wrote nothing still leaves an earlier sealed stage resumable, as `TestSkillEvalFailedRerunKeepsSealedAgentWrites` requires.

## Verification Notes

- Run an arm successfully, rerun it with an adapter that writes facts and returns an error, then adopt it by case ID.

## Implementation Notes
