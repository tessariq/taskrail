---
id: T-523-recheck-prompt-before-a-workflow-publication
title: Recheck prompt and configuration before a workflow publication
status: todo
priority: low
spec_ref: specs/v0.5.0.md#safe-review-artifact-publication
dependencies: []
updated_at: "2026-12-26T09:00:14Z"
---

# T-523-recheck-prompt-before-a-workflow-publication Recheck prompt and configuration before a workflow publication

## Description

Gap, reproduced with a temporary test hook in both storage modes while working on
T-504; older than that task. The spec requires every review publication to check the
complete proposal, the raw configuration bytes, and the resolved prompt template
again immediately before it commits. Task, spec, and decomposition publication do
this. Workflow publication rechecks the spec, `HEAD`, memory, and destination, but
not these three.

A changed prompt or proposal goes unnoticed only for milliseconds. The configuration
is never read, so in local storage an edit goes unnoticed for almost the whole
command, 2.7 seconds with 600 files. In committed storage the check for a clean
worktree catches most of these edits. The published bytes are still the checked ones
and nothing is overwritten, but the report can name a prompt template that was no
longer current.

Outcome: workflow publication refuses the same late changes as the other review types.

## Acceptance

- A prompt template that changes after the locked read refuses with `source_changed`; a changed proposal or configuration file refuses with `write_conflict`.
- Each refusal leaves no journal, fence, lock, or published file.
- An edit after the fence blocks neither the publication nor its recovery.

## Verification Notes

- Extend the late-change cases of the workflow publication test, which already cover the spec, `HEAD`, memory, and destination.

## Implementation Notes
