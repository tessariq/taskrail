---
id: T-604-show-upgrade-obstacles-in-the-preview
title: Show every file that stops the upgrade in its preview
status: todo
priority: low
spec_ref: specs/v0.5.0.md#layout-compatibility-and-upgrade
dependencies: []
updated_at: "2026-12-28T19:28:45Z"
---

# T-604-show-upgrade-obstacles-in-the-preview Show every file that stops the upgrade in its preview

## Description

Bug, reproduced on Linux with the real CLI while reviewing T-602; older than that task. The
preview of the layout 2 upgrade is clean, but the apply refuses in these cases. Nothing is
written:

- `STATE.md`, a task, or another file in the planning directory or `.taskrail` has a second hard
  link. The error says what to do.
- A directory of an installed packaged skill holds a link that is no packaged file. The error is
  only `filesystem snapshot conflict: entry "x" changed while inspecting`.
- From the source, on Windows: a reparse point that is neither a symlink nor a junction, such as
  a WSL link, in the planning directory.

If `specs/README.md` is missing and `specs/` holds any link, the preview refuses too, but with
the same misleading message.

Outcome: the preview of the upgrade names every file that would stop the apply, with a step that works.

## Acceptance

- Each case above is refused in the preview with the path and a step, or the documentation states the limit.
- The rule is the one of the transaction, not a second copy of it.

## Verification Notes

- Real CLI: a project from v0.4.0 with each case; preview, apply, the printed step, and apply again.

## Implementation Notes
