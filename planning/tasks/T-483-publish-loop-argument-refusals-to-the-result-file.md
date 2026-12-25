---
id: T-483-publish-loop-argument-refusals-to-the-result-file
title: Publish loop argument refusals to the result file
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#cross-platform-autonomous-loop
dependencies: []
updated_at: "2026-12-25T01:36:47Z"
completion_id: "47ee50838f6d468926ba7a64faafcaed"
last_verification_id: "a2bf6424a378c1e208711e9ab063e3bb"
last_verification_result: pass
last_verified_at: "2026-12-25T01:36:47Z"
last_verified_completion_id: "47ee50838f6d468926ba7a64faafcaed"
---

# T-483-publish-loop-argument-refusals-to-the-result-file Publish loop argument refusals to the result file

## Description

Bug, reproduced with the real CLI at c08362e while fixing T-479. With a valid
`--result-file`, `loop` refuses `--check ""`, `--timeout 0s`, or a missing child
command on the terminal but writes no result file. The spec says that once the
destination is valid, every ordinary terminal refusal, including an argument
refusal, attempts to publish exactly one envelope. A caller that reads only the
result file cannot tell such a refusal from a run that was killed.

Cause: `newLoopCmd` runs `ValidateLoopInvocation` in cobra's `Args` step, which
returns before `runLoopWithResultFile` prepares the destination. T-479 avoided
this for its own refusal by checking in `LoopPreflight`.

Related gap, reproduced at 390f7b3: T-479 checks for an empty
`--allow-prompt-override-sha256` after the implicit local bootstrap. In a Git
repository without Taskrail, the refusal therefore comes after `.taskrail` was
created and `.git/info/exclude` was edited. An empty `--check` changes nothing.

Outcome: an argument refusal reaches a valid result file and leaves the
repository unchanged.

## Acceptance

- With a valid `--result-file`, each refusal from `ValidateLoopInvocation` publishes one `invalid_arguments` envelope there, and no child starts.
- An invalid destination keeps its own error code and writes nothing.
- Without `--result-file`, argument refusals behave as before. Dry-run still rejects a result file.
- Argument refusals, including an empty `--allow-prompt-override-sha256`, come before the implicit local bootstrap and write nothing to the repository.

## Verification Notes

- CLI test with an empty `--check`, a zero `--timeout`, and a missing child, each with a valid destination, plus one invalid destination as control. `assertLoopResultRefusal` in `cmd/taskrail/loop_result_file_test.go` already checks both kinds.

## Implementation Notes

- 2026-12-25T01:36:46Z: With a valid --result-file, every ValidateLoopInvocation refusal and a repeated flag now publish one envelope. The destination is checked first and keeps its own error. Refusals that need no repository, including an empty prompt authorization and an unresolvable --check, come before the implicit local bootstrap. An authorization without a replacement prompt depends on repository prompts, and parallel execution depends on committed storage, so both still refuse after the bootstrap, as the spec allows. Flags that cannot be parsed are T-485; refusals lost when publication fails later are T-486.
- 2026-12-25T01:36:47Z: verification pass id a2bf6424a378c1e208711e9ab063e3bb previous none completion 47ee50838f6d468926ba7a64faafcaed
