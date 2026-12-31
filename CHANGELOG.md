# Changelog

All notable user-visible changes to Taskrail will be documented in this file.
The [releases page](https://github.com/tessariq/taskrail/releases) shows which versions are published.

## Unreleased

## v0.5.0

Taskrail v0.5.0 can run the tasks that you allow unattended, keep a plan out of Git, and publish
reviews of specs and tasks. Every `--json` command now returns one versioned document. A v0.4.0
project needs an upgrade first. The binary stays provider-neutral and never calls a model.

### Upgrade from v0.4.0

Until you upgrade a project, commands that change its plan refuse with `incompatible_layout`, and
read-only commands still work. First commit your work and stop every older Taskrail process.

1. Run `taskrail init`. It changes nothing, and lists what the upgrade writes and the flags it needs.
2. Run `taskrail init --apply --confirm-quiescent` with those flags. A project that v0.4.0 created
   needs `--extract-continuation-notes`, which moves the notes in `STATE.md` to `planning/NOTES.md`,
   or `--drop-continuation-notes`. With installed skills, add `--with-skills --force`.
3. Run `taskrail validate`, then commit everything as one commit. To go back, revert that commit.

Everyone who works on an upgraded project needs v0.5.0. v0.4.0 refuses it, but **v0.3.0 and older
still change it and damage the plan**. See `docs/migration.md`.

### Known limits

- `loop --parallel` — a child that resolves a conflict can drop or change a product file that had no
  conflict, and the batch still reports `batch_pass`. Let `--check` build and test the whole product.
- `import --apply` — a new version of a spec can leave the plan invalid, and the text output still
  reports success. Run `taskrail validate` after each import.
- `init` — succeeds although Git ignores `planning/` or `specs/`, and a clone then lacks the plan. Run
  the `git check-ignore` command in `docs/commands.md` before you commit a new plan.
- `init --local` — `git clean -fdx` and `git clean -fdX` delete a local plan, and Git cannot restore
  it. Use `git clean -fdx -e .taskrail` to keep it.

### Added

- `taskrail loop -- <command>` — run a task that you allowed, or up to `--max-iterations`, each in a new
  child process, and check the commit and plan it leaves. `--dry-run` previews. See `docs/loop.md`.
- `loop --timeout`, `--check <path>`, `--result-file <path>` — limit the time of each child and check,
  run your own read-only check after each task, and write the outcome as JSON.
- `loop --parallel <n> --max-iterations <n>` — **experimental**: run up to that many tasks at once in
  private clones, then add their commits to your branch. Needs `--check` and Git 2.29.
- `loop --delivery review` — **experimental**: your own adapter publishes a parallel batch as one
  change. `docs/loop.md` lists the flags that it needs.
- `taskrail task loop allow|hold|clear|list` — decide for each task whether a loop may run it. A loop
  runs no task that you did not allow.
- `taskrail init --local` — keep a plan in `.taskrail/local/`, which Git ignores. `--with-skills` also
  installs skills that Git does not show. `local status` and `local path` inspect it.
- Local plans — commands warn with `local_head_drift` if the current history lacks the commit that the
  plan was made at. The warning blocks nothing.
- `taskrail local promote` — preview moving a local plan into committed files; `--apply` moves it
  without a Git commit, and `--with-skills` makes the skills visible to Git.
- `taskrail task show <task-id>` — print one task file and, with `--json`, its SHA-256.
- `taskrail task author <task-id> --body <file> --expect-sha256 <digest>` — replace the text of a
  `todo` task with a reviewed version if nobody changed the task since. Supports `--dry-run`.
- `taskrail task release <task-id> --reason <text>` — return an interrupted active task to `todo`.
- `taskrail task dependency add|remove <task-id> <dependency-id>` — change one dependency. Refuses
  cycles and missing tasks; supports `--dry-run`.
- `taskrail stats --active-spec` — count only tasks of the active spec. With `--format`, tasks of other
  specs that they depend on stay in the graph and are marked.
- `taskrail review publish --type task|spec|decomposition|workflow` — check a review against the exact
  files it covers and save it under `planning/reviews/`. Refuses if one of them changed.
- `taskrail review show <path>` — print a published review file and, with `--json`, its SHA-256.
- `taskrail prompt list|show|render` — inspect the built-in workflow prompts and fill one in for a
  subject. A file in `.taskrail/prompts/v1/` replaces one.
- `taskrail import` with `--review-manifest` and two digest flags — preview the tasks of a published
  decomposition; `--apply` creates them with their reviewed text. See `docs/commands.md`.
- `taskrail init --with-skills` — five new skills: `taskrail-loop`, `taskrail-spec-review`,
  `taskrail-task-review`, `taskrail-workflow-adversarial`, and `taskrail-sdd-handoff`.
- `taskrail-sdd-handoff` skill — turn reviewed OpenSpec or Spec Kit files into proposals for specs and
  tasks. It applies nothing.
- `taskrail lock status|clear` — inspect the lock that a killed command left, see the next step, and
  remove the lock if its owner is gone.
- `taskrail recover <transaction-id>` — preview the one safe way to finish or undo a killed upgrade,
  promotion, or similar change; `--apply` does it. Other plan commands refuse until then.
- `planning/NOTES.md` — `init` and `retrofit --apply` create this file for your own notes. Taskrail
  never rewrites it.
- `--json` for `start`, `complete`, and `block`.

### Changed

- Every `--json` command returns `schema_version`, `command`, `warnings`, and either `result` or `error`
  with a stable `code`. **Scripts must read the old payload under `result`.** Further changes there:
  - `validate` and every `validation` list each violation as `code`, `message`, and `path`, not as text.
  - `next`, `status`, `coverage --gaps`, and `spec activate` return `null` for a missing value or an
    unknown `priority`. A task without a title has `title: ""`.
  - `spec show`, `repair`, `retrofit`, and `import` always return all their members, empty if need be.
  - `verify` adds the verification and completion IDs, and always returns `followup_task_id`.
  - Warnings of `next`, `status`, and other commands are only in `warnings`, not in the payload.
  - `init` lists each file in `writes` instead of `changes`, has no `mapping`, and adds its settings and
    the skills. `status` adds `storage`.
  - `spec show` adds the SHA-256 of the spec, and `stats` adds `scope`.
  - `import --apply` adds coverage and validation. After a failure it reports no partial result.
- In a Git repository without a plan, most commands that change one, such as `next` or `task new`, start
  a local plan and say so. Before, they failed. Run `taskrail init` first for a committed plan.
- Read-only commands in a repository without a plan name the commands that create one. Before, they
  reported only a missing `STATE.md`.
- Only one command at a time can change a plan; a second one refuses with `lock_held`. If a write
  fails, Taskrail undoes the change. After a kill, `taskrail lock status` names the next step.
- `validate` also refuses links in the plan, a spec path such as `./specs/v0.1.0.md` in `STATE.md`, an
  incomplete loop policy, and a `.taskrail/config.yml` that Git ignores.
- `verify --result pass` warns if the task is not completed yet, and still records the result. It
  refuses a task with an unknown status.
- `verify` and `complete` give each run an ID, so that a pass counts only for the latest completion.
  Report directories end with that ID, and `validate` finds reports that contradict their task.
- Notes, reasons, and follow-up descriptions of several lines are written as a quote, so that a heading
  or code fence in one cannot change the structure of a task file or `STATE.md`.
- `STATE.md` has no `## Notes` section any more. Use task notes or `planning/NOTES.md`.
- `init`, `retrofit --apply`, and `local promote --apply` add a `.gitignore` rule for
  `planning/artifacts/`. Your own rules stay.
- `init`, `retrofit`, and the upgrade refuse before any write if Git ignores `.taskrail/config.yml`, or
  if files of an existing plan are missing or belong to something else. They name the next step.
- Commands that change a plan refuse links in it, and `init --with-skills` refuses to write skills
  through a link. `docs/migration.md` has the steps for both.
- `import --apply` never replaces an existing spec. Before, a second import deleted your edits in it.
- `import --emit-prompt` asks for one independent outcome in each task and for complete task IDs, and
  `task new` scaffolds a task with the same guidance.
- `task rename` no longer stages anything in Git. After a kill, follow `docs/commands.md`.
- Unexpected arguments and unknown subcommands, such as `init sub/dir` or `task lsit`, now fail. Before,
  they were ignored or printed help, and the exit code was 0.
- `init --with-skills` — installed skills follow the Agent Skills format, with the Taskrail version in
  their metadata. They work with a local plan and with another `planning_dir`.
- Packaged skills quote `"${TASKRAIL:-taskrail}"`, so `TASKRAIL` must name one executable. For a command
  with arguments, use a small script.
- `autonomous-task` and `autonomous-backlog` run `complete` before `verify`, use one independent review
  by default, and follow the manual-testing rules of your repository.
- `autonomous-manual-test` tests your product in the test modes that your repository documents, or else
  in a temporary sandbox. Before, it tested Taskrail commands by default.
- `taskrail-decompose` needs a published spec review, and publishes a reviewed draft before it imports
  tasks. `autonomous-recovery` uses the steps of `taskrail-repair`.
- `.taskrail/config.yml` — `implementation_review_max_rounds` sets how many review rounds, 1 or 2, a loop
  asks for at most. The default is 1.
- Taskrail needs Git 2.11 or later, `loop --check` needs 2.15, and a local plan needs 2.25.2.

### Fixed

- `validate` lists every violation in its text output. Before, it printed only `state invalid`.
- `init` finishes a first `init` that was interrupted, and works beside empty `planning/` or `specs/`
  directories and with a custom `specs_dir`. Before, it reported success for an invalid project.
- `init` — the starter spec has a `summary` area that `coverage` counts, so a new project no longer
  shows `N/A`.
- The status in `STATE.md` is `blocked` only for blocked tasks of the active spec. For a file from an
  older version, run `taskrail repair --apply` once.
- `task rename` also updates the blocker and the next action in `STATE.md`. Before, `unblock` could not
  clear the entry of a renamed task.
- `start` with an unknown task ID says so while another task is active. Before, it named that task.
- Commands work in a directory that you entered through a symlink into the repository.
- `import --help` and the `taskrail-import` and `taskrail-retrofit` skills no longer announce a mode
  that calls a model.

## v0.4.0 - 2026-07-30

Fourth release. Taskrail makes active-spec work safer to author and
select, adds atomic task rename/repoint operations and mechanical spec/gap review,
and makes binary, layout, and installed-skill version skew visible before it can
damage tracked state. The core remains deterministic and provider-independent.

### Added

- `taskrail spec diff <from> <to>` — read-only, mechanical anchor-set delta between
  specs: definitive added/removed areas plus supplemental best-effort rename
  candidates. Never writes tracked state or gates validation; supports `--json`.
- `taskrail task rename <id>` — atomically re-slug a task's id and filename, body
  heading, inbound dependencies, and current-task pointer. `--slug` is normalized
  but uncapped; `--title` derives a capped slug. Supports `--dry-run` and `--json`.
- `taskrail task repoint <id>` — move an open task's `spec_ref` with `--area` or
  `--spec-ref`, then re-project `STATE.md`. Supports `--dry-run` and `--json`.
- `taskrail task new --area <anchor>` — resolve a task's `spec_ref` against the
  active spec without copying its path; mutually exclusive with `--spec-ref`.
- `taskrail next --include-off-spec` — one-shot recovery that ranks runnable work
  across all specs and clearly flags an off-spec selection in text and JSON.
- `taskrail status` — active-spec drift breakdown: counts open work
  on and away from the active spec, then lists away-task ids and `spec_ref` values.
  Read-only; supports `--json`.
- `taskrail coverage --gaps` — advisory read-only structural gap analysis over
  covered active-spec areas. Scope with `--area`; opt into an exit-code policy with
  `--fail-on`; consume structured candidates with `--json`.
- `taskrail-decompose` and `taskrail-gap` skills — draft tasks for uncovered spec
  areas and add semantic review to mechanical gap signals; proposals remain
  reviewable and require explicit promotion into tracked state.
- `taskrail init --with-skills` — stamp installed skills with the writing Taskrail
  version. Commands warn about stale copies and name `init --with-skills --force`
  as the explicit remedy without blocking transitions or corrupting JSON output.

### Changed

- Packaged state-writing skills now run the source checkout's
  `task taskrail:check` before tracked bytes change, refusing stale or wrongly
  resolved working-tree binaries without affecting installed adopter workflows.
- `taskrail next` — anchor idle selection to the active spec: only `todo` tasks
  on that spec are ranked by default. Older runnable work is reported as skipped;
  an off-spec active task remains selected with a warning.
- `taskrail task new` — derive a slugged id and filename from `--title`
  (`T-<n>-<slug>`). Accented Latin text is folded to readable ASCII, title-derived
  slugs are capped, explicit `--slug` values are normalized but uncapped, and an
  empty normalized slug falls back to a warned bare id.
- `taskrail import --apply` and `taskrail verify --create-followup` — derive capped,
  title-based task ids and filenames; empty slugs keep the warned bare-id fallback.

### Fixed

- Repository discovery now accepts macOS's system `/var` alias and validates
  Windows 8.3 path ancestors; durable file modes use native Windows semantics.
- Spec anchor parsing now ignores ATX-looking lines inside backtick and tilde
  fences across validation, inspection, coverage, gap analysis, and spec diff.
- Release builds now consistently report a `v`-prefixed version, and publishing
  portably refuses missing or whitespace-only versioned changelog sections.
- Every command now refuses a repository recording a `layout_version` newer than
  the binary supports before reading or writing state, not only during `init`.
- `taskrail task new` and `task rename` now honor explicitly empty `--slug`
  selectors; title-derived slug caps preserve whole tokens and fall back to a bare id.
- `taskrail task rename` now refuses an invalid post-rename preview before writing
  the task, inbound dependencies, or `STATE.md`.
- State-writing notes, reasons, task titles, follow-ups, and imported drafts now
  reject concrete gitignored `planning/artifacts/` paths before writing committed
  content that a later `validate` would reject.
- `taskrail import --apply` now reports every file written or possibly touched by
  a failed apply, including failed spec writes and created tasks; JSON marks the
  result `"partial": true` while the command exits non-zero.
- `taskrail verify` and `taskrail block` now reuse `## Implementation Notes` in
  CRLF-authored tasks; the task-body guard ignores scaffold headings inside fenced
  examples and checks every scaffold section for duplicates.
- `taskrail task new`, `task repoint`, and `import --apply` now write a canonical
  `spec_ref` path and reject no-op repoints between equivalent spellings.
- Layout-marker and skill-backup errors now name repository-relative paths once,
  avoiding machine-specific absolute paths and duplicated error text.
- Installed-skill skew warnings now ignore adopter-owned skills outside Taskrail's
  embedded package, including nested skills under supported install targets.

## v0.3.0 - 2026-07-14

Third release. Taskrail gains read-only insight into tracked work — `status`,
`stats`, and `coverage` report progress, aggregate metrics, and spec-linkage
without touching state — plus a `spec` command family for inspecting and
authoring specs, `unblock` to release blocked tasks, and Windows install via
WinGet. The core CLI stays provider- and tooling-independent.

### Added

- `taskrail spec` — spec command family. `spec activate <version>` repoints the
  active spec in `STATE.md` and re-validates (the CLI-only writer of the active
  spec); `spec list` and `spec show <version>` (with `--anchors` for `spec_ref`
  values) inspect specs read-only; `spec add <version>` scaffolds a new spec.
  Completion completes spec versions and `<path>#<anchor>` values. Supports `--json`.
- `taskrail coverage` — advisory read-only spec-linkage analysis: per-area
  decomposition and implementation coverage, a reverse map of the covering task
  id(s), orphan tasks, and a drift summary. `--min <pct>` opts into CI gating;
  `--area <anchor>` narrows to one area. Never writes state or fails `validate`.
  Supports `--json`.
- `taskrail status` — read-only snapshot: active spec, task counts, the next
  eligible task (marked not persisted), blockers, last verification, and a
  coverage/drift summary. Leaves the working tree clean. Supports `--json`.
- `taskrail stats` — read-only aggregate metrics: status distribution, blocked
  ratio, spec coverage, and dependency shape. `--format dot|mermaid` exports the
  task dependency DAG instead. Leaves the working tree clean. Supports `--json`.
- `taskrail unblock <task-id>` — return a blocked task to todo so it re-enters
  `next` selection and drop its `STATE.md` blocker entry (others keep theirs);
  `--reason` appends a note. Supports `--json`.
- Windows install via WinGet: `winget install Tessariq.Taskrail` (amd64/arm64),
  with Windows `.zip` assets on the GitHub Release. Availability follows a
  moderated PR to `microsoft/winget-pkgs`.

### Changed

- `taskrail init --with-skills` now also installs the `autonomous-recovery`,
  `autonomous-manual-test`, and `taskrail-spec` skills; `--force` reinstalls the
  embedded skills over existing copies, backing up any locally-modified file
  first. Still opt-in and non-destructive by default.
- Shipped agent skills now invoke the CLI through `${TASKRAIL:-taskrail}`; set
  `TASKRAIL=/path/to/taskrail` to override (it resolves to the installed binary
  otherwise).
- `taskrail repair` also reconciles a `status_summary` left stale against a single
  `in_progress` task; still `STATE.md`-only and dry run by default.
- CLI file-read errors now name a repo-relative path instead of the absolute
  repository location.

### Fixed

- `taskrail task new` now allocates the next id from the highest numeric prefix
  across bare and slug-suffixed ids, so all-slug-suffixed repos no longer restart
  at `T-001` and collide; `validate` now flags two files sharing a numeric prefix.
- `taskrail block` now keeps every blocked task's reason in `STATE.md` instead of
  overwriting the list with only the most recent.
- `taskrail complete` now leaves `status_summary` as `blocked` when other tasks
  remain blocked, instead of resetting to `idle`.

## v0.2.0 - 2026-07-07

Second release. Taskrail builds on the stable v0.1.0 repo contract to make adoption
in existing repositories easy: guided retrofit, LLM-free import of rough notes into
spec/task drafts, opt-in shippable agent skills, a version-aware non-destructive
`init`, and conservative mechanical `STATE.md` repair — all while keeping the core
CLI provider- and tooling-independent.

### Added

- `taskrail repair` — reconcile mechanical `STATE.md` drift (stale `current_task`
  pointer or task counts) against the task files. Dry run by default; `--apply`
  rewrites `STATE.md` only (never a task file) and re-validates. Judgement calls
  (missing `spec_ref`, dependency cycles, multiple in_progress) are left to
  `validate`. Supports `--json`.
- `taskrail task new` — scaffold a task file with the next free id. Requires
  `--title` and `--spec-ref`; supports `--priority`, repeatable `--dep`, `--json`.
  Runs `validate`'s checks at creation so an invalid task never lands.
- `taskrail task new --follow-up <parent-id>` — scaffold a follow-up: inherits the
  parent's `spec_ref` and adds it as a dependency.
- `taskrail import` — build spec/task drafts from a markdown source without an LLM.
  `--to tasks|spec|planning` previews a draft; `--emit-prompt` prints a paste-ready
  agent prompt; `--apply <draft.json>` validates and writes real files. Supports
  `--json`. (`--llm` deferred to v0.3.)
- `taskrail retrofit [notes]` — guided bootstrap for a non-standard repo: detect
  layout, scaffold, and adopt reviewed notes as tracked work. Dry run by default;
  `--apply` scaffolds without overwriting. Supports `--json`.
- `taskrail init --with-skills` — install the shippable tracked-work agent skills
  (`autonomous-backlog`, `autonomous-task`, `autonomous-verify`, `taskrail-repair`,
  `taskrail-import`, `taskrail-retrofit`). Opt-in; re-running never overwrites edits.
- `taskrail init` is now version-aware and non-destructive: writes a
  `.taskrail/config.yml` layout marker, adopts an existing v0.1.0 layout, and
  migrates older layouts (dry run, `--apply` to write). Never rewrites human content.
- `taskrail validate` now detects dependency cycles and committed references to
  gitignored `planning/artifacts/` paths.
- Homebrew install: `brew install tessariq/tap/taskrail` (macOS and Linux).

### Changed

- `taskrail import --apply` is now atomic — pre-flights all checks before writing,
  so a failing draft leaves the repo unchanged.
- `taskrail verify` records a portable, path-free result in committed `STATE.md`;
  gitignored artifact paths no longer leak into `relevant_artifacts`.
- `taskrail init` no longer pre-creates gitignored artifact directories; `verify`
  creates them on demand.

### Fixed

- `taskrail validate` no longer fails on a fresh clone when the gitignored
  `planning/artifacts` tree is absent.

## v0.1.0 - 2026-06-19

First shippable release. Taskrail is a manual-first, LLM-provider-agnostic CLI for
repo-native tracked work, proving the repository contract, deterministic task
progression, the authoritative `STATE.md`, and verification as a first-class concept.

### Added

- `taskrail init` — initialize Taskrail structure (`specs/`, `planning/`, starter `STATE.md`) in the current repository.
- `taskrail validate` — validate folder layout, task shape, dependency and spec references, and `STATE.md` consistency.
- `taskrail next` — deterministically select the next eligible task (supports `--json`).
- `taskrail start <task-id>` — mark a task active and update `STATE.md`.
- `taskrail complete <task-id>` — mark a task completed from an implementation perspective (supports `--note`).
- `taskrail block <task-id>` — mark a task blocked and record a `--reason`.
- `taskrail verify <task-id>` — record a verification outcome and write artifacts under `planning/artifacts/verify/`; can create a follow-up task via `--create-followup`.
- `taskrail version` — print the CLI version (also `--version`), injected at build time via `-ldflags`.
- Bootstrap repository structure, specs, planning workflow, and mirrored skills.
