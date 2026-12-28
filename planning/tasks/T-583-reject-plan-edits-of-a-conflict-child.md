---
id: T-583-reject-plan-edits-of-a-conflict-child
title: Reject plan edits of a conflict child
status: todo
priority: high
spec_ref: specs/v0.5.0.md#parallel-isolated-clone-batches
dependencies: []
updated_at: "2026-12-28T04:04:02Z"
---

# T-583-reject-plan-edits-of-a-conflict-child Reject plan edits of a conflict child

## Description

Bug, reproduced at 1335f4f with the real CLI and scripted children. When two parallel tasks
conflict, an integration child resolves the conflict. Afterwards Taskrail checks only that the
repository is valid and that the planning inputs are staged. It does not check what the child
changed in the plan. Each of these still ends as `batch_pass` with exit 0:

- The child runs `git checkout HEAD -- planning; git add -A`. The task is reported as
  integrated and published, but it is still `todo`, and the next loop runs it again.
- The child changes another task from `hold` to `allow`. The next loop launches a task that a
  person had held.
- The child edits the acceptance criteria of the task. A spec or config edit passes as well.

Review delivery has the same gap. A worker that makes such an edit is rejected.

The spec says that the per-task commit contains the terminal task bytes, and that the child
cannot drop acceptance or change task relationships or policy. A replay conflict is normal in
parallel use, and one mistake of the child is enough. The result is a false success.

Outcome: a batch reports a task as integrated only if its commit carries the plan changes that
the worker delivered and no others.

## Acceptance

- After a conflict resolution, a lost or changed terminal task state, another task's changed policy, dependencies, or text, and a spec or config edit each reject that candidate as `integration_failed`. The reason names the file.
- A rejected candidate stays unpublished and later independent candidates are still considered.
- A resolution that touches only product, test, or documentation files still passes, and so do follow-up tasks that the worker created.
- `STATE.md` is still reprojected by Taskrail and never blamed on the child.
- Local and review delivery behave alike. Local storage is covered.

## Verification Notes

- Real CLI with scripted children: resolve one conflict correctly, restore `planning/`, lift a hold, weaken the acceptance criteria, edit the spec, and edit the config. Then run a second loop.

## Implementation Notes
