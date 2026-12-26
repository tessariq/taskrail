---
id: T-503-import-reviewed-drafts-in-local-mode
title: Preview and apply reviewed drafts in both storage modes
status: todo
priority: high
spec_ref: specs/v0.5.0.md#adversarial-spec-to-task-decomposition
dependencies: []
updated_at: "2026-12-26T03:25:23Z"
---

# T-503-import-reviewed-drafts-in-local-mode Preview and apply reviewed drafts in both storage modes

## Description

Bug, reproduced at 13417a4 by the final acceptance check. The reviewed import has
two gaps:

- In local storage, `import --apply <published draft> --expect-sha256 … --review-manifest … --expect-review-sha256 …` fails with `no such file or directory`, although `review show` reads the same logical path. The same command works in committed storage. So `taskrail-decompose` cannot finish in local mode.
- Without `--apply`, the digest and manifest flags are ignored in both modes, and the draft is parsed as Markdown or refused. The spec requires a preview with the same flags, and the machine companion gives it `ImportV2ApplyResult` with `applied:false`.

Outcome: a published decomposition can be previewed and applied in both storage modes.

## Acceptance

- Apply resolves the published draft and manifest through active storage. Physical `.taskrail/local/` paths stay refused.
- Preview runs every check of apply, reports the same tasks and coverage with `applied:false`, and writes nothing.
- The digest and manifest flags are never silently ignored: a combination that does not use them is `invalid_arguments`.
- V1 preview and apply keep their behavior.

## Verification Notes

- Real CLI: publish, preview and apply in both modes; a stale draft digest, a stale manifest digest, and a missing file in both modes.

## Implementation Notes
