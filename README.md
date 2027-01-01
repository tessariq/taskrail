<img alt="Taskrail" src="assets/logo/lockup-horizontal-mono-dark.svg#gh-dark-mode-only" height="56">
<img alt="Taskrail" src="assets/logo/lockup-horizontal-mono-light.svg#gh-light-mode-only" height="56">

[![CI](https://github.com/tessariq/taskrail/actions/workflows/ci.yml/badge.svg)](https://github.com/tessariq/taskrail/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/tessariq/taskrail)](https://github.com/tessariq/taskrail/releases)
[![Go Version](https://img.shields.io/github/go-mod/go-version/tessariq/taskrail)](https://github.com/tessariq/taskrail/blob/main/go.mod)
[![License: Apache-2.0](https://img.shields.io/badge/License-Apache--2.0-blue.svg)](https://github.com/tessariq/taskrail/blob/main/LICENSE)

# Taskrail

**Keep long-running work on the rails — in your repo, in plain Markdown, for humans and AI agents alike.**

## The Problem

An agent finishes a session and the plan is gone. The next session re-derives it,
picks a task someone already did, or declares work "done" with nothing to show
for it. You get plausible-looking progress and no way to audit it.

Chat history is not a work ledger. Neither is an issue tracker your agent cannot
reach, or a `TODO.md` nobody validates.

Taskrail puts the ledger in the repository: tracked work as Markdown files with a
machine-checkable schema, a generated current-state projection, and a CLI that
owns every status transition. Same repo, same question, same answer — whether a
person or an agent is at the keyboard. Git supplies history and review. There is
no database, no daemon, and no hidden automation.

```sh
taskrail init          # adopt Taskrail in an existing repo, non-destructively
taskrail validate      # confirm the layout and state are consistent
taskrail status        # active spec, task counts, and what's next
```

## Use Cases

### 1. Drive an AI agent through tracked work without losing the plot

The agent asks the CLI what to do next instead of guessing, and cannot fake a
transition — every status change goes through a command that rewrites the
ledger.

```sh
taskrail task new --title "Add a login page" --area summary    # creates T-001-add-a-login-page
taskrail next --json                                           # deterministic selection
taskrail start T-001-add-a-login-page                          # mark it active
taskrail complete T-001-add-a-login-page --note "implemented"  # implementation done
taskrail verify T-001-add-a-login-page --result pass --summary "acceptance met"
```

These commands work as printed after `taskrail init` in a new project. In a project
with its own spec and tasks, replace two values:

- `summary` with an area of the active spec, which
  `taskrail spec show <version> --anchors` lists.
- `T-001-add-a-login-page` with the full ID that `next` reports as `task_id`. **The
  number alone, such as `T-001`, is refused.**

Selection follows status, dependencies, priority, and stable tie-breaking, and is
anchored to the active spec — so a fresh session lands on the same task a stale
one would. Every `--json` command emits one versioned envelope
(`schema_version`, `command`, `warnings`, and exactly one of `result` or
`error`), so an agent parses one shape.

The packaged `autonomous-task` and `autonomous-backlog` skills follow your
repository's manual-testing policy, including requirements for non-visible
changes. Without a policy, they require manual testing for visible workflow
behavior, not for every task. Required manual testing stays sandbox-first.
The packaged `autonomous-recovery` entry point delegates to `taskrail-repair`
for the shared inspect, dry-run, review, apply, and revalidate procedure. Both
entry points stop on ambiguous or non-mechanical state; neither permits
hand-editing authoritative state or implementing unrelated changes.
The `autonomous-manual-test` skill exercises your product's acceptance criteria
using your documented test modes, with a temporary sandbox fallback when none
are documented. Its evidence and temporary test code are never committed.

For unattended runs, `loop` executes explicitly allowed tasks inside operator-set
bounds — see [docs/loop.md](docs/loop.md). A failed or interrupted child that
leaves HEAD unchanged reports `child_failed`; repository integrity violations
still take precedence as `invalid_postflight`. Canonical lifecycle writes without
verification are accepted: a clean committed completion reports
`completed_unverified`, while start or block alone has candidate `no_progress`.
After rework, `validate` and loop preflight accept the earlier verification as
history. Only a new passing `verify` can confirm the new completion.
Sequential runs optionally accept a caller-owned `--check <path>`: a read-only
executable gate after each delivered completed pass. Failure stops with
`check_failed` and retains the delivered commit and result-file evidence.
Each verification gets a fresh identity, so sequential children can complete
and verify multiple tasks in one invocation, with or without a check.
**`--parallel` above one and `--delivery review` are experimental in v0.5.**
Effective parallel widths above one require `--check`: each replayed integration
commit must pass, and the aggregate child is followed by a final check on the
same head before local publication. Failed candidate checks roll back without
blocking later independent work; mutation, an unverified rollback, or a process
that may still be running stops the batch without publication.
Parallel `--delivery review` refuses `unsupported` before any adapter call by
default, or `invalid_arguments` when executed without `--timeout` or
`--result-file`. Explicit `--review-protocol checked-combined-v1` with both opts
into a cooperating schema-2 adapter: one combined change preserves per-task
commits and can advance the target only to the exact aggregate-checked head.
Checks precede branch/change publication; target/source/check/approval drift
refuses without retry. Receipts distinguish applied, refused, and unknown
outcomes, never claiming remote rollback. See [review delivery](docs/loop.md).
Parallel integration commits include reprojected `STATE.md` counts for all work
accepted so far, rather than the last worker's isolated counts.
If publication refuses after integration passes, the default `failure` retention
keeps the integration workspace and reports unpublished tasks as pending.
`--keep-workspaces never` removes it and warns that unpublished work may be lost.
**A child that resolves a conflict can drop or change a product file that had no
conflict**, and the batch still reports `batch_pass`. Taskrail does not notice that, so
let `--check` build and test the whole product
([details](docs/loop.md#what-a-conflict-child-can-lose)).
Every replayed candidate must pass repository validation before its integration
commit. Conflict-resolution children must also leave HEAD unchanged, resolve
every unmerged path, stage none of the conflict markers that Git wrote, and leave
planning files, specs, prompts, and config as the replay produced them, except for
`STATE.md`, which Taskrail projects again.
Otherwise that candidate is rejected and rolled back to the prior integration
head; earlier and later independent successes can still publish.

An abruptly killed coordinator's staged binary no longer blocks later runs with
the same executable. See [guarded loop recovery](docs/loop.md#recovering-an-abruptly-killed-coordinator)
before clearing an abandoned lock or removing leftover staged copies.

### 2. Adopt it in a repository that already has work in flight

Nothing is rewritten and nothing is generated behind your back.

```sh
taskrail init --apply                             # scaffold specs/ + planning/
taskrail import notes.md --to tasks > draft.json  # rough notes -> task drafts, no LLM
# now add a "spec_ref" to each task in draft.json, such as "specs/v0.1.0.md#summary"
taskrail import --apply draft.json                # check the draft and write real files
taskrail validate
```

- **Run `validate` after every import.** A new version of a spec can lack a heading that
  an existing task refers to. The import then still reports success, but the plan is
  invalid ([how to fix it](docs/commands.md#import-drafts)).
- **Check that Git does not ignore the plan before you commit it.** `init` also succeeds
  if a rule in your `.gitignore` covers `planning/` or `specs/`, and a clone then lacks
  the plan. [One command](docs/commands.md#when-git-ignores-other-files-of-the-plan)
  shows it.

`retrofit` handles messier existing layouts, `repair` reconciles mechanical
`STATE.md` drift, and `--with-skills` installs the packaged agent skills. `import`
never calls a model: it structures what you wrote, and `--emit-prompt` hands an
agent a prompt for a richer draft you then review.

### 3. Make "done" mean something

Completing implementation and verifying it are separate steps. `verify` runs no
checks: first run the ones that the task's `## Verification Notes` names. Then
`verify` records the pass/fail result and the summary that you attest, and can
open the follow-up task in the same breath:

```sh
taskrail verify T-001-add-a-login-page \
  --result fail \
  --summary "missing dependency check" \
  --create-followup \
  --followup-title "Add dependency validation" \
  --followup-priority high
```

Each run leaves plain files under
`planning/artifacts/verify/<task-id>/<timestamp>-<verification-id>/` —
`plan.md`, `report.json`, `report.md`. They hold your summary and stay local: the
tree is gitignored (a fresh `taskrail init` inside a Git worktree writes the
`.gitignore` rule for you). Running `verify` again adds a new record instead of
restoring an old one. The task file and `STATE.md`, which you commit, keep the
result, time, and IDs, and stay valid without the reports. See
[what `verify` records](docs/commands.md#what-verify-records).

### 4. See where the work actually stands

All read-only, all safe to run mid-session:

```sh
taskrail status               # live snapshot, incl. work pointing away from the active spec
taskrail stats                # aggregate metrics and dependency graphs
taskrail stats --active-spec  # the same, for tasks of the active spec only
taskrail coverage             # which spec areas have no task linked
```

`coverage --gaps` extends this with mechanical structural-gap *candidates* —
never violations, and never a reason `validate` fails.

### 5. Keep the plan out of Git

Use a local plan to try Taskrail, or in a repository whose history should not show it:

```sh
taskrail init --local      # the plan lives in .taskrail/local/, which Git ignores
taskrail local status      # where it is, and whether it can be promoted
taskrail local promote     # preview moving it into committed files; --apply moves it
```

The other commands work as with a committed plan, with two exceptions: a parallel loop
refuses a local plan, and a sequential loop stops if a commit [names the plan, credits
Taskrail, or has an agent as its author](docs/loop.md#commits-with-local-storage). If
you want the packaged skills, use `taskrail init --local --with-skills` at the start,
because a local plan cannot get them later. In a Git repository without a plan, most
commands that change one, such as `next` or `task new`, start a local plan by themselves
and say so. For a committed plan, run `taskrail init` first. A local plan does not start if
the project has files of its own in `specs/` or `planning/`, and it stops working if they
arrive later ([two ways out](docs/commands.md#when-the-project-gets-its-own-specs-or-planning)).

**`git clean -fdx` and `git clean -fdX` delete a local plan, and Git cannot restore
it.** Use `git clean -fdx -e .taskrail` to keep the plan
([details, also for skills](docs/commands.md#git-clean-deletes-a-local-plan)).
**`git worktree remove` deletes the local plan of that worktree too**, without a warning
([how to keep it](docs/commands.md#git-worktree-remove-deletes-a-local-plan)). Clones, CI,
and other people do not have a local plan until you promote and commit it.

## What It Is Not

- Not a built-in LLM provider integration — Taskrail is provider-agnostic and
  manual-first.
- Not a sandbox, container, or worktree orchestrator.
- Not a background daemon, distributed worker pool, or multi-lane scheduler.
  The one exception is `loop --parallel`: a bounded foreground batch that runs
  tasks in private clones and integrates their commits one at a time. It is
  neither a sandbox nor a daemon.
- Not a built-in *semantic* spec-to-task generator or reviewer — the binary
  provides mechanical reports and reviewed write boundaries, while optional
  skills let an external agent supply judgement.

## Install

```sh
brew install tessariq/tap/taskrail     # macOS and Linux
winget install Tessariq.Taskrail       # Windows
taskrail --version
```

From source (needs Go `1.26`):

```sh
go install github.com/tessariq/taskrail/cmd/taskrail@latest
```

Taskrail needs Git 2.11 or later. **Parallel loops need Git 2.29 or later**, and
sequential loops with `--check` need 2.15 ([details](docs/loop.md#git-version)). Use
2.25.2 or later for a [local plan](docs/commands.md#when-git-ignores-the-marker).

A plain `go build`/`go install` reports version `0.0.0-dev`; release builds inject
it with `-ldflags "-X main.version=vX.Y.Z"`. Tagged `v*` releases are published
automatically with [GoReleaser](https://goreleaser.com) for Linux/macOS/Windows on
`amd64`/`arm64`. Shell completion ships via Cobra —
`source <(taskrail completion bash)`, and `taskrail completion --help` for zsh and
fish.

## What a Task Looks Like

```md
---
id: T-001-bootstrap-repository-structure
title: Bootstrap repository structure
status: todo
priority: high
spec_ref: specs/v0.1.0.md#summary
dependencies: []
updated_at: "2026-08-05T00:00:00Z"
---

# T-001-bootstrap-repository-structure Bootstrap repository structure

## Description

Create the initial Taskrail structure, specs, and planning area.

## Acceptance

- `planning/STATE.md` exists.
- `taskrail validate` passes.

## Verification Notes

- Run `taskrail validate` and record the successful observation.

## Implementation Notes
```

Task files are the durable ledger. `planning/STATE.md` is the *generated*
projection of them — active spec, current task, status summary, blockers, next
action, latest verification result. Never hand-edit it or a status field; the
`taskrail` commands own those writes. Repository-wide human context belongs in
`planning/NOTES.md`, a human-owned sidecar the CLI creates once and never
rewrites.

Create and steer tasks through the CLI rather than editing frontmatter:

```sh
taskrail task new --title "Add machine envelope" --area uniform-agent-machine-results
taskrail task rename T-007-add-machine-envelope --slug envelope  # re-slug id + filename atomically
taskrail task repoint T-007-envelope --area some-anchor          # move it onto another spec area
taskrail task dependency add T-010-api T-009-model               # one reviewed edge
```

## Repository Layout

```text
.
├── AGENTS.md          # guidance for coding agents
├── cmd/taskrail/      # CLI entry point
├── internal/          # core packages
├── planning/          # task ledger, generated STATE.md, optional human NOTES.md
└── specs/             # versioned, normative product specs
```

## Development

[mise](https://mise.jdx.dev) provisions the pinned toolchain (Go, `task`,
`lefthook`, `golangci-lint`) from `mise.toml` — optional; direct `go` commands
and the `Taskfile.yml` targets work without it:

```sh
mise run setup        # provision, build taskrail onto PATH, wire the git hooks
task check            # the CI checks and build-test jobs, step for step
task check:planning   # the planning/docs CI lane, step for step
```

CI is the authoritative gate: `ci.yml` runs lint, the guard-script tests, and
the build/test matrix over Linux, Windows, and macOS; `planning.yml` gates
planning, spec, and doc changes; `commit-policy.yml` checks every pushed commit
for agent attribution and agent author identities. Tests keep `task check` and
`task check:planning` identical to those jobs. The
[lefthook](https://github.com/evilmartians/lefthook) hooks mirror the fast
checks locally: `pre-commit` refuses staged merge markers, agent identities,
and a `STATE.md` that differs from its projection, and runs the doc-pinning
tests when docs change; `commit-msg` enforces the message policy; `pre-push`
re-checks attribution, then runs `task lint` and `task test:short`. Do not
bypass them with `--no-verify`. See
[CONTRIBUTING.md](CONTRIBUTING.md) for the PR checklist and the AI-assisted
contribution policy, and
[AGENTS.md](AGENTS.md#running-the-cli) for the binary-freshness
contract that matters when hacking on Taskrail itself.

Maintainer [skill evaluations](docs/workflow/skill-evaluation.md) seal artifact
namespace identities for resume and optional pinned baseline adoption. Legacy
stages and explicitly enumerated raw-copy adoption remain compatible, without
claiming historical namespace protection.

## Status

Taskrail is an in-progress open-source project. This README describes `v0.5.0`. The
[releases page](https://github.com/tessariq/taskrail/releases) shows which versions are
published, and `taskrail --version` shows yours. A project from `v0.4.0` needs
[an upgrade](docs/migration.md) before `v0.5.0` can change its plan.

- `v0.1.0` — the repository contract: deterministic task progression, the authoritative `STATE.md`, verification as a first-class concept.
- `v0.2.0` — adoption in existing repositories: `retrofit`, LLM-free `import`, opt-in agent skills, non-destructive `init`, `STATE.md` repair.
- `v0.3.0` — read-only insight (`status`, `stats`, `coverage`), the `spec` family, `unblock`, WinGet install.
- `v0.4.0` — active-spec selection and authoring, slugged creation with atomic rename/repoint, mechanical spec/gap review, version-skew detection.
- `v0.5.0` — a bounded loop for unattended tasks, local plans that Git ignores, published reviews of specs and tasks, one JSON shape for every command, recovery after a killed command, and human-owned notes. Parallel loops and review delivery are experimental.

New v0.5 spec reviews publish schema-2 manifests retaining declared review
rounds and explicitly unverified disposition claims. Decomposition requires
that evidence; schema-1 spec reviews remain readable as history only. See the
[reviewed import contract](docs/import-contract.md) for the boundary.

Roadmap beyond that is tracked in [`specs/README.md`](specs/README.md). The
versioned specs in `specs/` are the normative source of truth for release scope
and behavior.

## Read Next

- [`docs/commands.md`](docs/commands.md) — command reference: write effects, the JSON envelope, selection, locks and recovery, slugs, repoint, imports
- [`docs/loop.md`](docs/loop.md) — bounded unattended execution
- [`docs/migration.md`](docs/migration.md) — layout upgrades
- [`AGENTS.md`](AGENTS.md) — guidance for coding agents
- [`CHANGELOG.md`](CHANGELOG.md)

## License

Apache-2.0. See [LICENSE](LICENSE).
