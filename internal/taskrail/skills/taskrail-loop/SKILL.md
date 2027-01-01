---
name: taskrail-loop
description: Interactively configure and supervise one bounded Taskrail loop invocation
---

# taskrail-loop

Interactively configure and supervise one bounded Taskrail `loop` invocation.
You are the operator-facing parent supervisor. Taskrail is the coordinator: it
alone selects work, owns task lifecycle writes, integrates accepted workers,
reprojects state, updates refs, and publishes its result. A caller-owned review
adapter owns its own external provider credentials and operations.

Require the installed `taskrail` binary on `PATH`. Invoke it only through
`"${TASKRAIL:-taskrail}"`. Never use a source-tree runner.

## Authority Boundaries

The skill does not select a task, does not cherry-pick, does not stage, does not commit,
does not merge, and does not push. It does not enter a worker or
integration workspace, repair state, change refs, clear a lock, or retry a
worker. It does not infer a provider command, credentials, a review adapter, a
CI result, approval, quota state, reset time, or destructive authorization.

Treat structured dry-run and terminal result-file envelopes as authoritative.
Streamed coordinator, worker, adapter, and provider output is diagnostic only;
it can be incomplete or sensitive and must not override the terminal envelope.

## Gather Unresolved Choices

First tell the operator, even if the caller already chose one of them:
**`--parallel` above one and `--delivery review` are experimental in v0.5.**

Ask only for choices not already supplied by the caller. State these safe defaults
before asking:

- Sequential execution: `--parallel 1`.
- One task: `--max-iterations 1`.
- Configured implementation-review rounds: omit `--max-review-rounds` unless the
  caller explicitly needs `1` or `2`. Without it, Taskrail uses the repository's
  `implementation_review_max_rounds`, which is `1` unless someone changed it.
  The prompt gives the agent this limit; Taskrail does not count reviews.
- No Taskrail deadline: omit `--timeout` unless the caller selects a positive
  duration. Without it, a child that hangs blocks the loop until an interrupt.
  Review delivery requires one.
- No caller-owned check: omit `--check` unless the caller supplies a read-only
  executable for a sequential run. Effective parallel widths above one require
  a caller-supplied check; stop if it is missing. Never infer a check command.
- Parallel clone depth `1`, workspace retention `failure`, and the temporary
  directory of the system as workspace root.
- Local delivery: `--delivery local`; remote CI is `not_checked` unless the
  caller supplies a separate read-only CI observer.

Ask for an opaque child argv after `--`, not a shell command string. It must name
a real caller-owned executable and arguments. Stop if a missing provider command,
model option, credential decision, review adapter, or required destructive
authorization is missing. Do not guess or substitute one.

For sequential execution, offer the optional `--check <path>` gate as a
caller-owned choice. It runs once after each final `completed_pass`, before
reselection, at the repository root with no arguments or shell, empty stdin,
the caller environment without added delegation credentials, and `--timeout`
applied independently. Missing/non-executable paths refuse before launch.
Dry-run resolves and hashes without running it. For effective parallel widths
above one, require `--check`: Taskrail checks each replayed integration commit,
then checks the final unchanged aggregate-child head before local publication.
Failed candidates roll back while later independent work can proceed; mutation
stops the batch fail-closed. Diagnostics retain checked-head and process evidence.
Never replace this deterministic executable gate with an agent's own claim that
checks passed. Effective width is `min(--parallel, --max-iterations)`, not
frontier size. One parallel invocation runs exactly one frontier, so with
`--parallel` above one never offer a larger `--max-iterations`. Parallel
`--delivery review` with a check refuses `unsupported` before workspaces, workers,
or adapter calls unless the caller explicitly chooses
`--review-protocol checked-combined-v1`; missing-check refusals take precedence.
So does a missing `--timeout` or external result file when executing, which is
`invalid_arguments` with or without that protocol. The protocol also requires a
cooperating schema-2 adapter. Stop if the caller has not chosen the protocol or
lacks any of these. Never choose it for the caller or assume that an adapter supports it.
Dry-run neither calls the adapter nor refuses a missing `--timeout`, so settle
both before the preview. No remote rollback is implied.

For parallel execution, ask for a positive width, an optional existing private
workspace root outside the repository, clone depth, and retention policy. The
root must belong to the caller, give no access to others (`chmod 700`), and have
no symbolic link in its path. On Windows, do not offer a root: Taskrail always
refuses `--workspace-root` there. With retention `failure`, unpublished work
stays in a worker or integration workspace. Warn that with `never` all workspaces
are deleted and unpublished work can be lost. Also warn that a child that
resolves a conflict can drop or change a product file that had no conflict, and
the batch can still report `batch_pass`. Recommend a `--check` that builds and
tests the whole product.

At an effective width of one, omit `--workspace-root`, `--clone-depth`,
`--keep-workspaces`, `--delivery`, `--review-adapter`, and `--review-protocol`:
Taskrail refuses them, even with their default values. If the caller chose
one of them with a value other than its default, do not drop it silently: ask for
an effective width above one, or stop.

For review delivery, require `--delivery review`, one explicit caller-owned
`--review-adapter <path>`, `--review-protocol checked-combined-v1`,
`--timeout <duration>`, and a new `--result-file <absolute-external-path>`;
reject adapter intent with `--delivery local`. Ask whether the operator requires only
Taskrail's local aggregate gate, or also an explicitly supplied read-only CI
observation. The CI observer is external evidence, never Taskrail attestation.

Ask for a new absolute result file destination outside the repository, Git
metadata, and managed inputs. It must be caller-owned, in an existing safe
directory, and absent. Do not reuse a result destination after any attempt.

## Preview And Confirm

Build and run the exact dry-run corresponding to the resolved choices. Dry-run
does not accept `--result-file` or a child argv:

```sh
"${TASKRAIL:-taskrail}" loop --dry-run --json \
  --max-iterations <n> --max-review-rounds <n> --timeout <duration> \
  --allow-prompt-override-sha256 <digest> \
  --parallel <n> --workspace-root <absolute-external-path> \
  --clone-depth <n|full> --keep-workspaces <never|failure|always> \
  --delivery <local|review> --review-adapter <path> \
  --review-protocol checked-combined-v1
```

Omit flags whose safe default remains selected. For local delivery, also omit
`--review-adapter` and `--review-protocol`. If a replacement prompt is in use,
require the caller to supply its exact `--allow-prompt-override-sha256`
authorization; never compute or invent the digest.
For a check, add the same `--check <path>` to preview and execution,
and include its reported absolute path and SHA-256 in the confirmed plan.

Only `action: run` permits confirmation. Report `action:none` as a no-work,
non-launching terminal outcome, and stop on `action:invalid`; neither permits a
result destination, confirmation, or execution.

Explain the structured dry-run before asking for confirmation:

- The selected task or ordered parallel frontier, deterministic rank, and every
  excluded, held, or ineligible task.
- Frozen base/ref and Git, lock, storage, prompt, review, execution, workspace,
  clone, retention, and delivery policies.
- That workers may finish out of order but integration considers accepted results
  in deterministic rank; a failed worker receives no replacement or retry.
- The local aggregate gate, review-adapter boundary, and remote-CI boundary.
- That Taskrail, not this skill, owns lifecycle, integration, state
  reprojection, refs, and publication.

Require explicit confirmation of that exact plan. A refusal, changed plan, or
failed dry-run stops without a mutating loop invocation, recovery apply, or
external write. Do not silently run a second dry-run or change policy after
confirmation; return to the operator for a fresh review when inputs change.

## Launch Once And Supervise

After confirmation, allocate the already-reviewed new result destination and
launch the coordinator exactly once with the same invocation choices:

```sh
"${TASKRAIL:-taskrail}" loop \
  --max-iterations <n> --max-review-rounds <n> --timeout <duration> \
  --allow-prompt-override-sha256 <digest> \
  --result-file <absolute-external-path> --parallel <n> \
  --workspace-root <absolute-external-path> --clone-depth <n|full> \
  --keep-workspaces <never|failure|always> --delivery <local|review> \
  --review-adapter <path> --review-protocol checked-combined-v1 \
  -- <child-command> <args...>
```

For review delivery, do not omit `--result-file`. Preserve stdout and stderr in a safe
caller-owned destination outside committed state when possible. Warn that those
streams may be sensitive and incomplete, and report preservation failure
explicitly. Never use free-form output as authority, launch a replacement
worker, launch a second frontier, or change invocation policy while supervising.
There is no retry of a coordinator, worker, or adapter operation.

On every exit, including interruption or non-zero exit, read the result file if
it exists as a schema envelope. A `result` carries the terminal diagnostic.
A postflight `error` carries that diagnostic under `error.details`. A common error may include a recovery record in `error.details.recovery`; report that
record without inferring worker, integration, or delivery facts. A malformed
file, or an absent file, means terminal evidence is unavailable. In every case,
report only available `outcome`, `next_action`, `validation`, `remaining_task`,
worker, integration, delivery, retained-workspace, and result-file facts; do not
invent missing fields. A null `remaining_task` with invalid `validation` means not
determined, not that no work is left. Preserve the coordinator's process result
and do not claim that an interrupt succeeded.

Report each parallel worker in deterministic rank, not completion order: task,
lifecycle outcome, candidate head/commit, containment or violations,
verification evidence, integrated state, and retained workspace. Then report
serial integration: accepted and unpublished tasks, one commit per accepted
task, mechanical `STATE.md` reprojection, bounded conflict-child outcome and
affected checks, aggregate-child/full-gate result, and final integrated head.

For local delivery, success requires the coordinator's aggregate build/test gate
and its guarded fast-forward result. Report remote CI as `not_checked` unless a
caller supplied a separate read-only CI observation, and label that observation
as external evidence. For review delivery, report every adapter-provided check
state. `checks: pass` is required before saying a merge is green; `fail`,
`pending`, `unknown`, timeout, drift, or adapter refusal is non-success. Never
bypass checks, force push, infer approval, or claim remote success not returned
by the caller-owned adapter.

## Recovery And Quota Observations

For a product transaction recovery, first inspect:

```sh
"${TASKRAIL:-taskrail}" lock status --json
```

Only when the retained transaction is blocked by that exact reported owner,
preview recovery with the exact observed operands:

```sh
"${TASKRAIL:-taskrail}" recover <transaction-id> \
  --take-over-lock <lock-id> --expect-sha256 <digest> --json
```

Explain the exact-observation takeover and mechanically derived action. Require
fresh explicit confirmation before repeating those exact operands with `--apply`.
Do not clear a lock, apply recovery, reuse a failed candidate, or retry work
automatically. Route `completed_unverified` to verification-only recovery; never
repeat complete.

If a caller-owned adapter, provider CLI, or operator reports quota exhaustion,
label the source and any reset text as attributed external evidence. Quote a
timezone or offset only when supplied; never parse, normalize, or invent a reset
instant. Keep supervising the one running coordinator so launched siblings can
drain and ordinary integration, delivery, and unpublished-candidate outcomes can
settle. Do not interrupt it, refund or carry forward consumed attempts, skip an
aggregate gate, wait in the background, persist launch intent, or automatically
relaunch.

Post-reset work is a new foreground invocation only: explain retained and
unpublished work, allocate a new result destination, obtain a newly explicit
finite iteration and parallel budget, run a fresh dry-run and preflight, and
require fresh confirmation. There is no background wait, session resume, worker
resume, and the skill must never automatically relaunch.

## Final Report

Conclude with separate statuses for workers, integration, delivery, local gate,
remote CI, result file, and recovery. Claim overall success only when the
operator's confirmed delivery and CI policy are satisfied. Otherwise report the
safe next action from the terminal envelope and the remaining risk without
performing another mutation.

For sequential checks, report `last_iteration.check`, including the executable
and stream digests, exit/signal/timeout, elapsed milliseconds through process
drain, and mutation/process violations. Null means absent or not attempted, not
a passing check. `check_failed` stops without retry or reset, retains the
delivered commit and completed-pass lifecycle candidate, and does not revoke
the persisted completion or verification. Taskrail compares managed inputs,
worktree content including ignored files, Git state, and repository-owned Git
configuration. Its Git delivery observations precede the check; warn that a
mutating check may have left drift that requires explicit operator inspection.
