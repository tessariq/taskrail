---
id: T-525-validate-the-restored-layout
title: Validate the restored layout after recover
status: todo
priority: medium
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-26T11:07:23Z"
---

# T-525-validate-the-restored-layout Validate the restored layout after recover

## Description

Bug, found during T-505 and older than it. When an interrupted layout 1 to 2 upgrade
is undone with `taskrail recover <transaction-id> --apply`, the command restores the
original files and exits 0, but reports `validation.valid: false` with two
`incompatible_layout` violations. `taskrail validate` accepts the same repository
directly afterwards.

Cause: the recovery service reads `layout_version: 2` from the fenced marker and
keeps it after it has restored the layout 1 files. `recoveredValidation` then
checks layout 1 files against the rules of layout 2. When the upgrade stopped before
it published any file, the preview of `restore_original` reports the same two
violations.

Impact: an operator or agent reads a correct recovery as a damaged repository and
may restore from Git or retry. No data is lost, and accepting the upgrade reports
the correct result.

Recommendation: after `restore_original`, read the layout marker again before the
validation. The preview must not report violations that exist only because of the
fenced marker.

## Acceptance

- After `recover --apply` restores a layout 1 repository, its `validation` in JSON equals the result of `taskrail validate`.
- The preview of `restore_original` reports no violation that the restored repository does not have.
- An accepted upgrade and the recovery of other commands report the same as before.

## Verification Notes

- Kill `taskrail init --apply --confirm-quiescent` on a layout 1 repository until the retained action is `restore_original`, then run `recover --apply` and `validate`.

## Implementation Notes
