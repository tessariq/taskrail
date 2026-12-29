---
id: T-438-state-plainly-what-verify-records
title: State plainly what verify records
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#verify-lifecycle-advisory
dependencies: []
updated_at: "2026-12-29T17:42:44Z"
completion_id: "bed89b5b98423e523c1c0841ddb37c7f"
last_verification_id: "b34a0dfc0f9d0edfda7603676b225b57"
last_verification_result: pass
last_verified_at: "2026-12-29T17:42:44Z"
last_verified_completion_id: "bed89b5b98423e523c1c0841ddb37c7f"
---

# T-438-state-plainly-what-verify-records State plainly what verify records

## Description

Doc gap. README.md says verification "writes inspectable evidence" and gives
"reproducible local output" under "Make 'done' mean something"; specs/v0.2.0.md
says raw evidence is reproducible by re-running `verify`; docs/commands.md says
`verify` "records evidence". In fact `verify` runs nothing: it records the
caller's `--result` and `--summary` in gitignored artifacts, and committed state
keeps only the result, IDs and timestamp. Re-running `verify` creates a new
record rather than reproducing the old one. Readers can mistake a recorded
claim for an executed check. Found in the 2026-10-31 critical review of the loop family at 5672a13.

## Acceptance

- README.md and docs/commands.md describe `verify` as recording an attested result and summary, not running checks.
- The docs say which parts are committed and which stay local, and drop the 'reproducible' claim.
- The docs point to Verification Notes as the place where the checks a verifier must run are named.

## Verification Notes

- Read the updated README and docs/commands.md against `Service.Verify`.

## Implementation Notes

- 2026-12-29T17:42:44Z: README.md and docs/commands.md now say that verify runs no checks and records an attested result and summary, what is for the user to commit and what stays local, and that Verification Notes name the checks to run. Checked against Service.Verify and real runs in committed and local storage. Shipped specs/v0.2.0.md is unchanged.
- 2026-12-29T17:42:44Z: verification pass id b34a0dfc0f9d0edfda7603676b225b57 previous none completion bed89b5b98423e523c1c0841ddb37c7f
