---
id: T-642-name-the-unsupported-workspace-root-on-windows
title: Name the unsupported workspace root on Windows
status: todo
priority: low
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-30T01:39:57Z"
---

# T-642-name-the-unsupported-workspace-root-on-windows Name the unsupported workspace root on Windows

## Description

Found by T-626 in the source, not confirmed on Windows. `loop --workspace-root` is not supported on
Windows. The permission check seems to run before the ownership check, so the refusal says that the
directory "must not grant group or other access". A user then changes permissions, which cannot help.

Outcome: the refusal tells a Windows user that the option is not supported there.

## Acceptance

- On Windows, `--workspace-root` is refused with a message that says it is not supported on this platform.
- On Linux and macOS, the messages for permissions and ownership stay as they are.

## Verification Notes

- Confirm the current message on native Windows first. Close the task if it is already correct.

## Implementation Notes
