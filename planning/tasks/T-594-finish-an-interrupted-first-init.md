---
id: T-594-finish-an-interrupted-first-init
title: Finish an interrupted first init
status: completed
priority: high
spec_ref: specs/v0.5.0.md#layout-compatibility-and-upgrade
dependencies: []
updated_at: "2026-12-28T15:43:34Z"
completion_id: "61c1190b9bd88b16bef86709b5cb89c0"
last_verification_id: "23276f5ee7e72f5fc41fee05940e4a5e"
last_verification_result: pass
last_verified_at: "2026-12-28T15:43:34Z"
last_verified_completion_id: "61c1190b9bd88b16bef86709b5cb89c0"
---

# T-594-finish-an-interrupted-first-init Finish an interrupted first init

## Description

Bug, reproduced at a9bd66f on Linux with the real CLI; older than that commit. A first
`taskrail init` that fails or is killed can leave empty `planning/tasks` and `specs`
directories, or some of the starter files. The next `taskrail init` takes them for an old
layout, writes only a layout 1 marker, and reports `adopted existing layout` with exit 0.
The project is then invalid and no printed step helps:

- `validate`: missing `specs/README.md` and `planning/STATE.md`, or `state schema_version must be 1`.
- `init`: `read state planning/STATE.md: no such file or directory`.
- `next` and `task new` advise the upgrade, which fails with the same error.

Ways to get there:

- A permission error: make `.claude/skills` read-only, run `init --with-skills`, make it writable, run it again.
- A kill during `init`, then the printed `lock clear`, then `init`.
- No failure at all: an empty `planning/tasks` exists before the first `init`.

From the source: `planInit` adopts whenever `layoutExists()` is true, and that does not
require the files that a real old layout has.

Outcome: `taskrail init` never reports success for a project that `validate` calls invalid because files of the layout are missing or belong to a newer layout.

## Acceptance

- After a failed or killed `init`, with and without `--with-skills`, running the printed steps and `init` again gives a valid layout 2 project.
- The same holds when empty `planning`, `planning/tasks`, or `specs` directories existed before.
- A real unmarked v0.1.0 layout is still adopted with the marker only, and no existing file is overwritten.
- If existing content is ambiguous, `init` refuses before any write and names what is missing.
- A project that an earlier build left with only a layout 1 marker gets a step that works.

## Verification Notes

- Real CLI: the three ways above; kill `init` at every rename and link with `strace -e inject`; repeat with `--json`.

## Implementation Notes

- 2026-12-28T15:43:34Z: Without a marker, init finishes its own leftovers, adopts a plan at the layout of its STATE.md, and refuses before any write if files of the layout are missing. The layout 2 upgrade completes projects that earlier builds left with only a marker.
- 2026-12-28T15:43:34Z: verification pass id 23276f5ee7e72f5fc41fee05940e4a5e previous none completion 61c1190b9bd88b16bef86709b5cb89c0
