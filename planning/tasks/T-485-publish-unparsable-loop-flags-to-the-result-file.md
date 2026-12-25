---
id: T-485-publish-unparsable-loop-flags-to-the-result-file
title: Publish unparsable loop flags to the result file
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-25T17:04:00Z"
completion_id: "52abdc030f6bd011d0d5332d45d501ac"
last_verification_id: "8aab57544990a49a4a0d263b4b72e7f5"
last_verification_result: pass
last_verified_at: "2026-12-25T17:04:00Z"
last_verified_completion_id: "52abdc030f6bd011d0d5332d45d501ac"
---

# T-485-publish-unparsable-loop-flags-to-the-result-file Publish unparsable loop flags to the result file

## Description

Bug, reproduced with the real CLI in T-483. `loop --result-file <valid path>
--timeout abc -- child` and an unknown flag such as `--nope` are refused on the
terminal, but no result file is written. The spec says that once the destination
is valid, every ordinary terminal refusal, including an argument refusal,
attempts to publish one envelope. It does not mention flags that cannot be parsed.

Cause: pflag stops at the first flag it rejects, before Taskrail's code runs. A
`--result-file` or `--dry-run` after that flag is never read, so publishing from
the flag-error handler would depend on flag order and could write a file for a
dry run. T-483 documents the limit in `docs/loop.md`.

T-434 has the same cause but covers only the envelope on stdout.

Outcome: a loop flag that cannot be parsed reaches a valid result file, or the
spec states which refusals cannot. A spec change needs maintainer approval.

## Acceptance

- A malformed value for a known flag, such as `--timeout abc`, publishes one `invalid_arguments` envelope to a valid `--result-file`, whichever flag comes first.
- An unknown flag either does the same or is excluded by the spec, and `docs/loop.md` agrees.
- Dry run never writes a result file, and an invalid destination keeps its own error code.

## Verification Notes

- CLI test with `--timeout abc` before and after `--result-file`, and with `--dry-run` as control.

## Implementation Notes

- 2026-12-25T17:03:59Z: A flag that loop cannot parse, malformed or unknown, is published as one invalid_arguments envelope to a valid --result-file in any flag order. Nothing is written for a dry run, a malformed --dry-run, a missing destination, or when a flag took the -- separator as its value and the arguments behind it change the destination or the dry run. An unusable destination keeps its own error and names the refused argument.
- 2026-12-25T17:04:00Z: verification pass id 8aab57544990a49a4a0d263b4b72e7f5 previous none completion 52abdc030f6bd011d0d5332d45d501ac
