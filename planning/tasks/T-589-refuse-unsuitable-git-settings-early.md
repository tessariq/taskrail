---
id: T-589-refuse-unsuitable-git-settings-early
title: Refuse unsuitable Git settings before a loop starts
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-28T04:04:11Z"
---

# T-589-refuse-unsuitable-git-settings-early Refuse unsuitable Git settings before a loop starts

## Description

Found at 1335f4f on Linux by the acceptance check with the real CLI. Some Git settings and
arguments give a loop a late or unclear failure:

- `GIT_ICASE_PATHSPECS=1` fails parallel loops with a Git message about pathspec settings.
- A global `merge.verifySignatures=true` ends local publication as `publish_failed`.
- `protocol.file.allow=never` or `GIT_ALLOW_PROTOCOL=https` fails every worker clone, although the dry run says `run`.
- The dry run says `run` when an inherited `TASKRAIL*` variable makes the real run refuse.
- `loop stray -- cmd` runs `stray` as the child.
- With stdout closed and no result file, a loop exits 0 although its report is lost. "When the output is closed" in `docs/loop.md` describes only non-zero exits.
- `lock status` names no step when the lock path is a directory.

No work is lost.

Outcome: a loop works with these settings, or refuses before any task runs and names the cause.

## Acceptance

- Each case above works, refuses before the first child, or is documented as a limit.

## Verification Notes

- Repeat each case with scripted children, with a dry run first.

## Implementation Notes
