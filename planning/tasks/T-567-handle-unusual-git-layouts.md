---
id: T-567-handle-unusual-git-layouts
title: Handle unusual Git layouts of local plans
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-27T08:26:32Z"
---

# T-567-handle-unusual-git-layouts Handle unusual Git layouts of local plans

## Description

Found at e8ee27a on Linux by the acceptance check with the real CLI. Unusual repository layouts of local plans:

- When a bare clone lies in `.bare` and a `.git` file points to it, `init` in that folder writes a plan that Git cannot commit. `init --local` there refuses with the misleading `not effectively ignored`.
- In a bare repository inside a managed one, `task new` adds the task to the outer plan without a warning.
- On Linux, a local plan cannot start in a folder whose path contains a backslash.
- Without the exclude block, the promotion preview succeeds and apply fails with an unrelated cause. `validate` stays valid while Git shows the plan.
- With a relative `GIT_DIR` in a subdirectory, the whole error is `exit status 128`.
- When a `.gitignore` includes `.taskrail/config.yml` again, a local start refuses with `repository_invalid` and does not name the rule. The spec says `path_blocked`.

None of them loses work. The first layout is fairly common among users of worktrees.

Outcome: each layout works, or is refused before a write with the real cause.

## Acceptance

- `init` refuses in a folder that is not a Git worktree although it has a `.git` file.
- A bare repository never uses the plan of an outer repository.
- The remaining cases work or name their cause and a step.

## Verification Notes

- Real CLI: build each layout and compare with an ordinary repository.

## Implementation Notes
