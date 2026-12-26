---
id: T-505-match-json-results-to-the-contract
title: Match every JSON result to the machine contract
status: completed
priority: high
spec_ref: specs/v0.5.0.md#uniform-agent-machine-results
dependencies: []
updated_at: "2026-12-26T12:27:55Z"
completion_id: "5b109de5bf1c08904b6f6d547b21f027"
last_verification_id: "c3dd2b26f11a96c97931a5f02d611200"
last_verification_result: pass
last_verified_at: "2026-12-26T12:27:55Z"
last_verified_completion_id: "5b109de5bf1c08904b6f6d547b21f027"
---

# T-505-match-json-results-to-the-contract Match every JSON result to the machine contract

## Description

Bug, reproduced at 13417a4 by the final acceptance check. Many `--json` results do
not have the shape that `specs/contracts/v0.5.0-machine-api.md` requires: every key
present, `null` or `[]` when empty, and exact nested objects. Examples:

- `validate`, `repair`, `task rename --dry-run` and `recover` return violations as plain strings instead of violation objects.
- `import --apply` lacks `schema_version`, `applied`, `coverage`, `validation` and the v2 digests; the import preview lacks `state_seed` and empty lists.
- `spec show` lacks `content` or `anchors`; `status` and `next` lack `task_id`, `title` and `priority` when no task is eligible.
- `repair`, `verify`, `stats`, `coverage --gaps` and `retrofit` omit empty members.
- `init --with-skills --force` does not name the backups of edited skills, in any mode. `writes` can: kind `skill`, action `create`.
- `loop --dry-run` in local storage reports `taskrail_metadata_commit_required: true`, although a local child must not commit metadata.

The existing checks cover the envelope and the loop report, not the other results.

Decision: the companion owns the wire shape, so unfiltered `stats --json` returns
`scope: null`, and the spec sentence "Default result payload gains no `scope`" is
corrected.

Outcome: a consumer that decodes strictly by the companion can read every result.

## Acceptance

- Every JSON command returns exactly the documented members and nested shapes, on success, with empty data, and in results that report invalidity.
- One contract check derives the expected shapes from the companion, covers every registered command, and fails when a member is missing, unknown, or `null` against the contract.
- Violation objects carry correct codes and paths; the text output of the commands does not change.
- Packaged skills, repository tools, and documentation that read the changed fields still work.
- `init` lists each skill backup it created in `writes`, for a forced refresh in both storage modes and for the layout 2 upgrade.
- The dry run reports the metadata commit rule of the active storage mode.

## Verification Notes

- Run every JSON command with the real CLI in both storage modes, on a populated, an empty, and an invalid repository, and compare it with the companion.
- Record which members changed for the changelog, because v0.4.0 consumers may read violations as strings.

## Implementation Notes

- 2026-12-26T12:27:54Z: Every JSON result matches the companion; one check derives the shapes from it and runs every registered command in both storage modes.
- 2026-12-26T12:27:55Z: verification pass id c3dd2b26f11a96c97931a5f02d611200 previous none completion 5b109de5bf1c08904b6f6d547b21f027
