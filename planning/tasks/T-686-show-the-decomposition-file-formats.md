---
id: T-686-show-the-decomposition-file-formats
title: Show the decomposition file formats
status: todo
priority: medium
spec_ref: specs/v0.6.0.md#unified-workflow-and-loop-integration
dependencies: []
updated_at: "2027-01-02T09:27:54Z"
---

# T-686-show-the-decomposition-file-formats Show the decomposition file formats

## Description

Found by the v0.5.0 release gate at cd7fa48, by reading and with a real agent (GLM 5.3 Flash through
OpenCode). The decomposition prompts and the `taskrail-decompose` skill do not give the shape of `source`
in the requirement trace, or the field names of the review `manifest.json`. An agent learns them only from
refusals. In the real session, the author agent searched the Taskrail binary for the format and left
placeholder files behind, which used up the first review pass. In the next session the agent learned the
trace and manifest formats from about ten refusals of `review publish --dry-run`, and then published and
imported the tasks. The full format is written only in the v0.5.0 spec of Taskrail, which another project
does not have.

Outcome: an agent can write valid decomposition files from the prompts and the skill alone.

## Acceptance

- The prompts or the skill show every field and allowed shape of the draft, the trace, the review report, and the manifest.
- A test fails if a shown shape no longer matches the decoder.

## Verification Notes

- Give a fresh agent only the skill and the CLI, and count the refusals that are about the format.

## Implementation Notes
