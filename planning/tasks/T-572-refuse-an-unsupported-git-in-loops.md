---
id: T-572-refuse-an-unsupported-git-in-loops
title: Document the minimum Git version and refuse older ones in loops
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-28T01:58:52Z"
completion_id: "a9cad46fbcaeba0d85ca027cd739c0fc"
last_verification_id: "fe0ba1c2ffe332542d2b64479d48e908"
last_verification_result: pass
last_verified_at: "2026-12-28T01:58:52Z"
last_verified_completion_id: "a9cad46fbcaeba0d85ca027cd739c0fc"
---

# T-572-refuse-an-unsupported-git-in-loops Document the minimum Git version and refuse older ones in loops

## Description

Gap, found while working on T-553: no document names a minimum Git version, and Taskrail does
not check it. With Git 2.25.1 a local `loop --parallel` run cannot publish, because `git fetch`
there does not know `--no-write-fetch-head`. The user learns this only after the tasks have run.

Parallel loops also pass `--no-auto-maintenance` to `git fetch`. From the source alone, these
two options look like the newest that Taskrail needs, and both probably arrived in Git 2.29.
This was not tested. Other commands and sequential loops may work with an older Git.

The maintainer decided for v0.5.0 to document the minimum, and to refuse an older Git when a
loop starts, before any task runs. Commands other than `loop` get no check.

Outcome: a user can read which Git version Taskrail needs, and a loop that this Git cannot
finish refuses before it starts any work.

## Acceptance

- The README names the minimum Git version next to the installation steps, and `docs/loop.md` names it for loops. If parallel loops need a newer Git than other commands, both numbers are given.
- Each number comes from running the real CLI with that Git version and with the last release before it, not from release notes alone.
- With a Git below the minimum of the requested loop mode, `loop` and its dry run refuse with `unsupported` before a child, a check, a clone, or an adapter starts. The message names the found and the needed version. The repository is unchanged and no lock remains.
- A loop mode that works with an older Git is not refused because another mode needs a newer one.
- Version texts such as `2.39.5 (Apple Git-154)` and `2.47.1.windows.1` are read correctly. A version text that cannot be read does not stop a loop.
- `specs/v0.5.0.md` states the refusal among the loop preconditions. The machine contract already allows `unsupported` there and does not change.

## Verification Notes

- Real CLI on Linux with several Git versions: `init`, `init --local`, a task lifecycle, `local promote`, a linked worktree, a sequential loop, and local and review delivery of a parallel loop with scripted children.
- Run each refused loop with a child that would leave a file, with `--dry-run`, and with `--result-file`.
- Name the platforms and versions that were not run.

## Implementation Notes

- 2026-12-28T01:58:52Z: Loops refuse a Git older than the requested mode needs: 2.29 for parallel loops, 2.15 for sequential loops with --check, 2.11 for other sequential loops. Each limit was found by running real Git releases on both sides. Follow-ups: T-581 and T-582.
- 2026-12-28T01:58:52Z: verification pass id fe0ba1c2ffe332542d2b64479d48e908 previous none completion a9cad46fbcaeba0d85ca027cd739c0fc
