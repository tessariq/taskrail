---
id: T-463-check-result-file-containment-when-discovery-fails
title: Check result-file containment when repository discovery fails
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies:
    - T-433-refuse-result-files-aliasing-repository-by-identity
updated_at: "2026-12-24T12:10:55Z"
completion_id: "50664866889c374d6711f09430efdd17"
last_verification_id: "affd2cb4673020d2eb27660681dfc1b8"
last_verification_result: pass
last_verified_at: "2026-12-24T12:10:55Z"
last_verified_completion_id: "50664866889c374d6711f09430efdd17"
---

# T-463-check-result-file-containment-when-discovery-fails Check result-file containment when repository discovery fails

## Description

Bug, reproduced on Linux during T-433. When repository discovery fails,
`runLoopWithResultFile` (cmd/taskrail/loop.go) publishes the error envelope
without calling `ValidateLoopResultFile`. With `layout_version: 99` in
`.taskrail/config.yml`, `loop --result-file <repo>/leak.json -- true` writes
`leak.json` into the worktree, even though the path is spelled plainly. The spec
requires the target to be outside the worktree and Git directories, and also an
envelope for every ordinary refusal once the destination is valid
(specs/v0.5.0.md#cross-platform-autonomous-loop).

## Acceptance

- When discovery fails but the worktree and Git directories can still be located, a destination inside them is refused with `path_blocked` and no file is written.
- A destination outside them still receives the discovery error envelope.
- When no repository can be located at all, an outside destination still receives the envelope.

## Verification Notes

- CLI test: an unsupported layout version with a destination inside the worktree, inside `.git`, and outside both; check the error code, the file, and `git status`.

## Implementation Notes

- 2026-12-24T12:10:54Z: When discovery fails, the result-file check locates the worktree, Git directories, and managed root from the filesystem without reading the Taskrail config. An unlocatable repository refuses every destination.
- 2026-12-24T12:10:55Z: verification pass id affd2cb4673020d2eb27660681dfc1b8 previous none completion 50664866889c374d6711f09430efdd17
