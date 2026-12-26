---
id: T-524-report-damaged-task-files-within-the-machine
title: Report damaged task files within the machine contract
status: todo
priority: low
spec_ref: specs/v0.5.0.md#uniform-agent-machine-results
dependencies: []
updated_at: "2026-12-26T11:07:22Z"
---

# T-524-report-damaged-task-files-within-the-machine Report damaged task files within the machine contract

## Description

Bug in hand-damaged repositories only, found during T-505. Some commands report a
damaged task file or `STATE.md` with values that the machine contract does not
allow, or print no JSON document at all.

A task file with `id: ""` still reaches reports, although an ID is never empty:

- `next` prints "no eligible task" in text. Its JSON returns `task_id: null` with the title of that task, the reason "next eligible todo", and `candidates: [""]`.
- `next --json` prints no JSON document and exits 1 when a task with an empty ID belongs to another spec and no task of the active spec is eligible, or when `--include-off-spec` selects that task. By then it has already written `next_action` and `updated_at` to `STATE.md`. `status --json` fails the same way and writes nothing. The cause is an empty `task_id` in a warning.
- `status` returns `""` in `blocked[].task_id` and `active_spec_drift.away[].task_id`.
- `coverage` returns `""` in `linked_tasks` and `orphans[].task_id`, and `spec activate` also in `previous_spec_orphans[].task_id`.
- `stats` returns `""` in `coverage.areas[].linked_tasks`, and `stats --active-spec` also in `spec_ref_issues[].task_id`.

Four more cases have other causes:

- `task loop allow`, `hold`, and `clear` return a `loop_policy` that does not exist, such as `odd`, in `prior.effective_policy` and `prior.persisted_policy`. With only `loop_reason` in the file, `prior.effective_policy` is `""`.
- `task author --json` prints no JSON document when another task file or `STATE.md` cannot be parsed. The contract gives this command no `repository_invalid` error, so the refusal cannot be published.
- `status --json`, `next --json`, and other commands that load all tasks print no JSON document when the name of an unreadable task file is not valid UTF-8, because the error message contains that name.
- `repair --apply` corrects a `schema_version` of 0 or 1, or a missing one, in `STATE.md`, but then reports `validation.valid: false` with `incompatible_layout` violations about the old file. `validate` passes directly afterwards.

Impact: a consumer that decodes strictly cannot read these results, and `next`
contradicts itself. After the failed `next --json`, `STATE.md` has changed although
the command reported a failure; the next `next` replaces the value. `validate` and
`task loop list` already report the file, so an operator can find it.

Recommendation: the reports refuse with `repository_invalid` and name the file, as
they do for a task file that cannot be parsed. This changes when these commands
refuse, also in text mode. The `task author` and `prior` cases need a maintainer's
decision on the contract: add `repository_invalid` to the errors of `task author`,
and make an invalid `prior` policy `null` or refuse it.

## Acceptance

- With a task file whose `id` is empty or missing, every command prints one JSON document, and no document contains an empty task ID.
- An unreadable task file whose name is not valid UTF-8 also gives one JSON document.
- `next` says the same in text and JSON.
- `next` does not write when it reports a failure.
- `task loop allow`, `hold`, and `clear` return only documented policies in `prior`.
- `task author --json` prints an error document when a task file or `STATE.md` cannot be parsed.
- After `repair --apply`, `validation` equals the result of `taskrail validate`.
- `validate` and `task loop list` still list the file with the other violations.

## Verification Notes

- Run each command that reports task IDs with the real CLI on tasks with an empty ID in status `todo`, `in_progress`, and `blocked`, on the active spec and on another one.
- Check that a repository with valid files gives the same output as before.

## Implementation Notes
