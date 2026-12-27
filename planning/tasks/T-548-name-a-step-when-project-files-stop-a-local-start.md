---
id: T-548-name-a-step-when-project-files-stop-a-local-start
title: Name a step when project files stop a local start
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-27T04:36:36Z"
---

# T-548-name-a-step-when-project-files-stop-a-local-start Name a step when project files stop a local start

## Description

Bug, reproduced on Linux with the real CLI by the review of T-542; older than that task. A
local plan starts only while the project has no files in `specs/` and `planning/`. If the
project has its own `specs/api.md`, or a plan of layout 1 without a marker, `init --local`
and implicit starts such as `next` refuse with `mixed committed/local Taskrail state at
<root>/specs`. There is no local state, and the message names no step. Read-only commands
explain the condition for own files, and work with a plan of layout 1.

This happens in normal use, because many projects have a `specs/` directory. It loses no
work and reports no false success. It does not block the project: a plan in committed
storage works, unless the entry of another local plan makes Git ignore its marker.

Outcome: the refusal of a local start names the files that stop it and a step that works.

## Acceptance

- With own files in `specs/` or `planning/`, the refusal of `init --local` and of an implicit start says that a local plan needs these directories without files, and names a step that works.
- With a plan of layout 1 without a marker, it names the step that keeps that plan.
- Beside the entry of another local plan, it names no command that then refuses.
- A real mix of committed and local state keeps its refusal and the steps of T-536.

## Verification Notes

- Real CLI: run `status`, `next`, `init --local`, and `init` with own `specs/api.md`, and with a layout 1 plan, each with and without a local plan in another worktree. T-545 covers the JSON output of the same refusal.

## Implementation Notes
