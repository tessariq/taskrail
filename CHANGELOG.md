# Changelog

All notable user-visible changes to Taskrail will be documented in this file.

## Unreleased

### Added

- Sequential `taskrail loop --check <path>` runs one caller-owned read-only
  executable after each delivered completed pass, with timeout and hashed
  process evidence. Failure stops with `check_failed` without resetting the
  delivered commit. Dry-run reports its resolved path and SHA-256.
- Parallel loops require `--check` at effective widths above one. Local replay
  checks reject failing candidates while later independent candidates proceed;
  a final check follows the aggregate child on the same head before publication.
  Diagnostics preserve checked-head and process evidence after rollback, and
  mutating checks stop the batch fail-closed.
- Parallel review delivery can explicitly opt into
  `--review-protocol checked-combined-v1` with a cooperating schema-2 adapter.
  Candidate checks and the aggregate/final same-head gate precede one combined
  review change, retaining separate task commits. Publication requires an exact
  checked-head conditional fast-forward and unchanged target/source/check/
  approval bindings. Receipts distinguish applied, refused, and unknown effects;
  no retry or remote rollback is claimed. Default review delivery still refuses
  before adapter calls; unsupported negotiation stops before workers/workspaces.
- `taskrail init` — inside a Git worktree, adds a marked `.gitignore` block
  keeping generated `planning/artifacts/` output out of Git status; existing
  user rules are preserved byte-for-byte and re-runs add nothing.
- `taskrail init` — the gated layout 1 → layout 2 upgrade now establishes the
  same artifact-ignore invariant: the write-free preview reports the
  `.gitignore` candidate, and the apply publishes it inside the one durable
  migration transaction, so a rolled-back upgrade restores the original bytes,
  a recovered one keeps the rule with the final layout 2, and an equivalent
  user rule, existing Taskrail block, or deliberate negation is never
  overridden or duplicated.

### Fixed

- The layout 2 upgrade refuses before any write, also in the preview, if Git still has `STATE.md`
  or tasks that are missing in the worktree, and prints the command that restores them. Before,
  it could create an empty plan and report success, for example in a sparse checkout.
- The layout 2 upgrade refuses before any write, also in the preview, if a file of the plan is a
  link that later commands do not accept, such as a linked `specs/README.md`. It names the link
  and the step that helps. Before, it reported success, and then `next`, `start`, and `task new`
  refused. `validate` now reports such a link in a layout 2 plan, and so do dry runs.
- On a local Windows drive, commands that change a plan refuse a file behind a junction that leads
  out of the repository, such as a `planning/tasks` junction to another folder. Before, they
  followed it and wrote there.
- The layout 2 upgrade with `--with-skills` also installs packaged skills that are missing, such as
  the five that are new since v0.4.0. The preview lists them if an installed skill needs the
  refresh. Before, they were missing without a message until a second `taskrail init --with-skills`.
- `taskrail init` with skills behind a link, such as a linked `.claude/skills`, refuses before any
  write and prints steps that keep the link. Before, it failed halfway or blocked the upgrade.
- `taskrail init` finishes a first `init` that failed or was killed, and works where empty
  `planning`, `planning/tasks`, or `specs` directories exist. Before, it reported
  `adopted existing layout`, wrote only a layout 1 marker, and left an invalid project that no
  printed step repaired. For projects already in that state,
  `taskrail init --apply --confirm-quiescent` now creates the missing starter files. In a
  layout 1 project in use, it creates a missing `specs/README.md`.
- `taskrail init` and `taskrail retrofit` refuse before any write, and name the reason, if the
  project would lack files of its layout or its `STATE.md` belongs to another layout. Before,
  they reported success and `validate` failed. `retrofit` leaves an older plan to `init`.
- `taskrail init` restores a layout 2 marker, not a layout 1 marker, for a layout 2 plan whose
  `.taskrail/config.yml` was deleted.
- `taskrail init` with a custom `specs_dir` in `.taskrail/config.yml` creates a `STATE.md` that
  points to the starter spec in that directory. Before, the project was invalid, and one from
  v0.4.0 could not be upgraded. The upgrade now corrects the path.
- The layout 2 upgrade works in a clone of a project without tasks. Before, it failed because Git
  does not keep the empty `planning/tasks` directory.
- The first `README.md` example works as typed in a new project. Before, `start`, `complete`, and
  `verify` refused its short task ID.
- `start` with an unknown task ID reports `task_not_found` also while another task is active.
  Before, it reported `invalid_status` and named the active task.
- The packaged `taskrail-loop` skill can run checked review delivery if you choose
  `--review-protocol checked-combined-v1`. Before, it said that this always refuses, and stopped.
- `taskrail loop --help` and the packaged `taskrail-loop` skill say that `--parallel` above one and
  `--delivery review` are experimental, and name the defaults of `--max-review-rounds` and
  `--workspace-root`, which Windows always refuses. Before, only the documentation did.
- `loop` stops with `invalid_postflight`, and a parallel worker fails, if the child hides an edit
  of a tracked file with `git update-index --skip-worktree` or `--assume-unchanged`. The reason
  names the file. Before, the loop reported success although no commit contained the edit. Your
  own flags and sparse checkouts do not stop a loop unless the child changes what you hid.
- The built-in `task-implementation` prompt tells the agent to run Taskrail through `$TASKRAIL`
  if it is set. Before, it did not say so, and `loop` refused changes by `taskrail` from `PATH`.
- The built-in review and decomposition prompts name the commands that read the spec, tasks, and
  earlier reviews, and use `$TASKRAIL` if it is set. Before, most named only paths, which do not
  exist in local storage. `task-implementation` now has all follow-up and evidence rules.
- The packaged skills work with another `planning_dir`: `taskrail-decompose` and `taskrail-repair`
  no longer name `planning/` in a command. `taskrail-gap` sends a reviewed batch through
  `taskrail-decompose`. Before, it named an import command that refuses such a batch.
- `loop` stops with `invalid_postflight`, and a parallel worker fails, if the child hides a new
  file with a new rule in `.git/info/exclude`, in your global ignore file, or in a `.gitignore`
  that hides itself among tracked files. The reason names the file. Before, the loop and its
  `--check` passed although the commit lacked the file. Ignored files from before the loop, files
  that your own rules or a committed `.gitignore` ignore, and verification artifacts do not stop
  a loop.
- The packaged skills work in a loop if the project path contains a space. Before, the child could
  not run Taskrail. `TASKRAIL` must now name one executable. If yours has arguments, such as
  `go run ./cmd/taskrail`, put the command in a small script and set `TASKRAIL` to its path.
- `loop` works with `rerere.enabled=true` in your Git configuration. Before, every parallel
  loop ended as `batch_failed`, and a sequential loop could end as `invalid_postflight`
  after its commit, usually the first one in a repository. Parallel `loop` does not use
  recorded resolutions when it replays a commit, so they never replace the conflict child.
- Parallel `loop` rejects a candidate as `integration_failed` if the child that resolves its
  conflict stages conflict markers that Git wrote, and names the file. Before, `git add` on an
  unresolved file was enough for `batch_pass`, and the branch got the markers unless a check
  noticed. Documentation that already shows such markers is accepted.
- Parallel `loop` tells the child that resolves a conflict which task, spec, commit, and files
  it works on, where the worker's verification reports are, and which changes get the candidate
  rejected. Before, the prompt contained none of this. File names are now quoted, one per line.
- A replacement `loop-integration` prompt can use tokens such as `{{TASK_ID}}`; they are empty
  for the aggregate child. Before, such a prompt failed the finished batch. One with an unknown
  token is refused before a parallel loop runs any task, also with `--dry-run`.
- Parallel `loop` rejects a candidate as `integration_failed` if the child that resolves its
  conflict loses or changes anything in the plan, and names the file. Before, the batch could
  report a task as integrated although it was still `todo`, or publish a lifted hold or an
  edited task, spec, prompt, or config. The child's edits of `STATE.md` are never published.
- Parallel `loop` rejects a candidate if Git fails to replay it without leaving a conflict,
  for example because a merge driver crashed. Before, the batch could report its task as
  integrated although it was still `todo`.
- Parallel `loop` resolves a conflict in `STATE.md` itself if the name of the planning
  directory contains a space or a non-ASCII letter. Before, it could hand that conflict to
  the child, and the candidate failed unless the child resolved it.
- `loop` and `loop --dry-run` refuse with `unsupported` if the installed Git is too old for
  the loop. Before, a parallel loop with Git older than 2.29 could run its tasks and then fail
  to publish them. Parallel loops need Git 2.29, sequential loops with `--check` 2.15, and
  everything else 2.11. The README and `docs/loop.md` now name these versions.
- `recover` works after a kill at any step of `init --local`, a local skill refresh,
  `local promote`, a layout upgrade, or another command that `recover` covers. Before, a kill
  while a file got its final name made every command refuse with "has 2 links", and
  temporary `.taskrail-durable-*` files could stay behind and block the next command.
  `recover` now removes the temporary files that provably belong to the killed command. It
  keeps a finished one that was edited since, and says to move it. A repository that an older version
  left with "has 2 links" recovers too.
- A failed `init --local`, or an implicit start such as `next`, no longer blocks the repository.
  Before, a full disk or a refused rename could leave a recovery that `recover` refused, and
  every plan command then reported it. A failure now leaves nothing behind, or the step that
  `lock status` prints works. If an older version left a repository in this state, `lock status`
  now names the files to set aside, and `init --local` then works again.
- A failed `init --local --with-skills` removes the empty skill directories that it created. A
  failed `init --local` no longer removes empty directories that were there before.
- A command that `recover` covers no longer leaves a temporary `.taskrail-durable-*` file behind
  when it fails and undoes its changes. Before, such a file could block the next command.
- If a temporary `.taskrail-durable-*` file that an older version left blocks a command with
  "mixed committed/local Taskrail state" or "contains adopter-owned content", the message now
  names the file and says to move it out of the worktree.
- Closing the terminal or losing the SSH connection now ends `loop` like Ctrl-C on Linux and
  macOS. Before, the loop left the repository locked and wrote no result file. A loop started
  with `nohup` still runs to its end.
- `local promote` works in a repository with several worktrees. Before, it refused beside
  any linked worktree and never worked in one. It now refuses only if Git would show files
  of a local plan, or skills, in another worktree, or if a worktree cannot be checked,
  for example because it was deleted but not pruned. The message names the worktree and a
  step.
- `local status` no longer reports `promotion_ready: true` when the preview of
  `local promote` refuses. Its `violations` now include the reason.
- `validate` no longer says valid while Git ignores the untracked `.taskrail/config.yml` of a
  committed plan. This could happen after a commit was undone and made again beside a local
  plan in another worktree: the new commit lacked the file, and only a clone showed it.
  `validate` and the `validation` in results now report `repository_invalid` with the rule,
  its file, and the `git add -f` to run. Commands that change the plan still work, but `loop`
  refuses to start until the file is committed, and `task loop list` exits 1.
- Commands work again in a repository entered in another letter case on macOS or through a
  junction on Windows, and beside a folder named the same except for letter case on Linux.
- In a directory entered through a symlink, commands now use the repository that Git uses
  there and report its physical path. A leading `../` in a path argument of `loop` means
  what the shell means. Inside a bare repository or the Git directory of a submodule,
  commands refuse instead of using the plan of the repository around it.
- Commands no longer report a valid repository that `taskrail validate` rejects. After a
  verification report was damaged, or the last verified task was deleted, `repair`, `spec
  activate`, `review publish`, and most commands that change a task said `valid`. They
  still work, and their JSON results now list the same violations as `validate`. The
  upgrade to layout 2 also reports a finding that it does not fix, such as an active spec
  outside `specs/`.
- Commands that correct an old `schema_version` or a leftover `continuation_notes` in
  `STATE.md`, such as `repair --apply`, no longer report the corrected finding.
- `recover --apply` no longer reports an invalid repository after it undid an interrupted
  layout 2 upgrade, or a valid one that the next command refuses because of a leftover
  temporary file. It now reports that refusal as a violation.
- The result of `loop --check` reports the validation after the check. Before, it could say
  valid although the check had damaged the plan; the loop failed anyway.
- `task author` refuses to write a task whose text has `loop_policy:` or `loop_reason:`
  behind a lone carriage return. Before, it reported success, and `validate` then failed.
- `taskrail import --apply` of a v1 draft no longer replaces a spec that an earlier import
  wrote. Before, a second import deleted hand edits in it and exited 0. Apply now refuses
  with `destination_exists` if a file, directory, or link already has the name of the
  spec, writes nothing, and says how to import the same source again.
- `import --apply` and `spec add` can create a spec on a filesystem without hard links.
  Before, `spec add` failed there.
- The `--emit-prompt` prompt and the import contract now say that a dependency names an
  existing task by its complete ID: `T-012-some-slug`, not `T-012`.
- `taskrail loop` no longer dies when the reader of its output goes away, as in
  `taskrail loop ... | head -1`, which left the lock and no result file. A child that can
  no longer write fails, and the loop then ends as after any other failed child.
- `taskrail loop --parallel` no longer overwrites or removes files that Git ignores when a
  worker commits the same path. Before, it did and reported `batch_pass`. Publication now
  refuses with `publish_failed`, names the files, and leaves the source unchanged.
- A parallel batch that removes an ignore rule no longer fails with `publish_interrupted`
  because Git now shows a file that the rule had hidden.
- In a repository without Taskrail, commands that need a plan and do not create one now
  fail with `not_initialized` and name `taskrail init` and `taskrail init --local`.
- `init --local` and implicit starts such as `next` now work in a worktree without a plan
  when `.git/info/exclude` still has Taskrail's unchanged block, because another worktree
  has a local plan or an earlier one was deleted. Before, they refused. Read-only commands
  there now say that there was a plan and name `init --local`, and the `local_initialized`
  warning says when a new, empty plan starts beside the entry of another one. A changed
  block, or an entry that Taskrail did not write, is still refused, and the message names
  the file. A start is refused while its new rules would make Git ignore uncommitted files
  of another worktree, such as the marker of a new committed plan.
- A worktree, submodule, or repository inside one with a plan, such as `.claude/worktrees/x`,
  can start its own plan. Before, every command there refused. Messages name both directories.
- `init --local` and implicit starts work in a worktree without a plan when a Git hook of
  another worktree of the repository runs them, also if that one has a committed plan.
- `init` in committed storage, `retrofit`, and the layout 2 upgrade refuse while Git ignores
  `.taskrail/config.yml` and does not track it. Before, they reported success, `git add -A`
  left the marker out, and only a clone showed that the plan was broken. A usual cause is
  the entry of a local plan in `.git/info/exclude`. The message names the rule, its file,
  and the next step.
- A switch to a branch with a committed plan, or a merge of one, no longer leaves a local
  plan and the committed one unusable without a way out. Git replaces the ignored
  `.taskrail/config.yml` of the local plan, and every command then refused on both branches.
  The refusal now names steps for each branch that restore the plan there and overwrite
  nothing. While a local plan is set aside, `init --local` and implicit starts such as
  `next` refuse instead of starting an empty one. `lock status` now works on the branch with
  the committed plan too, and says where an interrupted command can be recovered.
- `taskrail lock status` prints the command that works. For the lock of a killed loop
  it printed a `recover` command that always failed; it now prints `lock clear`. It
  prints `recover` alone only when `recover` accepts the retained transaction, also
  when no lock is left, and otherwise says what is unknown and gives a safe order. It
  prints no command while the owner's process is running on this host, and says when it
  cannot check an owner on another host. Most `recovery_pending` and `lock_held`
  errors point to `lock status`, and `recover` names `lock clear` when no transaction is
  retained. The JSON result and the error codes are unchanged.
- `lock clear` and `recover --take-over-lock` get past the lock of a crashed command
  when another process has its PID now, or when the killed process was not collected
  yet. Before, every writer stayed blocked until that process ended. While a
  process has the PID and nothing proves that the owner is gone, both still refuse with
  `lock_held`, and `lock status` names a safe manual step. For this, every writer on
  Linux and macOS now takes a kernel file lock on its lock record where the filesystem
  supports it.
- Commands now warn when the current history does not contain the commit a local plan
  was made at, with `local_head_drift` on stderr and under `warnings` in `--json`.
  New commits, and branches that contain that commit, do not warn. Before, only
  `local status` showed any drift. The warning blocks nothing and changes no exit code.
- With `--json`, `start`, `complete`, `block`, `unblock`, `task release|author|repoint`, and
  `task loop allow|hold|clear` now report a refused implicit local start as a JSON error,
  and so does `loop --result-file`. `task author --json` also does so for a repository that
  cannot be read. Before, some refusals gave no JSON, and stderr named only the error code.
- `--json` results now match the machine contract. Consumers that decoded v0.4.0
  results must adapt to these changes under `result`; text output is unchanged:
  - `validate` returns each of `violations`, and `repair`, `task rename`,
    `task repoint`, `recover`, and every other result with `validation` return each
    of `validation.violations`, as an object with `code`, `message`, and `path`
    instead of a string. `docs/commands.md` lists the codes.
  - `task loop list` and `loop --dry-run` give violations a more specific `code`
    than `repository_invalid` where one exists, and a `path` when one file is
    affected. So does the `validation` of a `loop --result-file` report.
  - `next` returns `task_id`, `title`, and `priority` as `null` when no task is
    eligible, and `status` does so under `next`. For a task without a title, both
    return `title: ""` instead of leaving it out.
  - `stats` returns `scope: null` without `--active-spec`.
  - `spec activate` returns `previous_spec_path: null` instead of `""` when `STATE.md`
    held no path.
  - `next` and `status` return `priority: null` for a priority that does not exist.
  - `spec show` always returns `content` and `anchors`, one of them `null` or `[]`.
  - `coverage --gaps` returns `selected_area: null` without `--area`, and
    `task_id: null` for a signal about an area.
  - `repair` always returns `changes` and `body_diff`.
  - `verify` returns `followup_task_id: null` without a follow-up.
  - `retrofit` always returns `mapping`, `bootstrap`, and `validation`.
  - `import` previews, also in `retrofit`, always return `state_seed`,
    `draft.tasks`, `draft.spec_sections`, `dependencies`, and section `body`.
  - `import --apply` of a v1 draft adds `schema_version`, `applied`, `coverage`, and
    `validation`, and always returns `spec_path`, `tasks`, and `tasks[].key`.
  - `init` lists each backup of an edited skill in `writes` with kind `skill`.
  - `loop --dry-run` reports `taskrail_metadata_commit_required: false` in local
    storage.
- `review publish --type workflow`, `review publish --type decomposition`, and the
  import of a reviewed decomposition now explain a refusal that is caused only by
  line endings which Git converted on checkout, mainly on Windows. The message names
  the file, the `.gitattributes` rule for the configured directory, and the steps
  that restore the exact files. The files are still refused, and the error codes are
  unchanged. `docs/commands.md` and the review skills name the rule to commit before
  the first publication.
- `verify` now refuses a task whose status is unknown, with `invalid_status` and before
  it writes, also in text mode. Before, `--result pass --json` recorded the
  verification, printed no JSON document, and exited 1.
- Most `--json` errors about an unreadable task file now name it in `details.paths`,
  and most refusals because validation failed list the reasons in
  `details.violations`.
- `validate` now refuses a file or dangling link in place of a verified task's report
  directory.
- `prompt render` names a review id that is not portable, such as one with upper-case
  letters, and the rule for valid ids. Before, it said that the path was outside its
  proposal subtree. The error code is still `path_blocked`.
- `import` previews and applies a published decomposition in committed and local
  storage, with the documented JSON result. Name it by its logical path; absolute
  and `./` draft paths are now refused.
- The layout 2 upgrade no longer destroys edited skills. It saves each one as
  `<file>.bak.<time>` beside the skill; untouched v0.4.0 copies get no backup.
- `init --with-skills --force` no longer destroys edited skills in local storage. It
  now saves and names a copy under `.taskrail/local/planning/artifacts/skill-backups/`,
  which Git ignores, also after `local promote`.
- `task dependency add` and `remove` now work on a list whose entries are not indented.
  Before, they reported `valid` and wrote a file that no longer parsed, which stopped
  every command that reads tasks. The command and its dry run now refuse if the edited
  file would not load with the reported dependencies.
- `task rename` of the last verified task no longer leaves an invalid repository.
  The verification summary in `STATE.md` now moves to the new id. The rename and its
  dry run now apply every rule of `validate`, so they no longer report `valid` when
  `validate` would fail, and the rename refuses to write such a result. If an earlier
  rename left your repository invalid, rename the task back or run `verify` again.
- `task rename` now updates `dependencies` in unindented, quoted, or commented list
  entries and in multi-line `[...]` lists. Before, it skipped them, reported `valid`,
  and left a dependency on a missing task. It now refuses frontmatter it cannot
  rewrite safely, such as an `id` on the line after its key.
- Headings, code fences, carriage returns, and copied verification lines in a new
  `--note`, `--reason`, `--details`, or `--followup-description` no longer make
  `validate` fail, a `loop` reject finished work, or `verify` refuse a follow-up.
  Text of more than one line is now written as a quote. `## Notes` in a block
  reason or task title no longer removes sections from `STATE.md`.
- `task author`, `review publish --type decomposition`, and the reviewed import refuse a
  task body with a code fence that is never closed, and name its line. Before, `validate`
  passed, and then a `loop` rejected finished work as `selected_task_mutation`.
- `task author` keeps all Implementation Notes of a task file with mixed line endings. Before,
  applying LF bodies twice to a CRLF task could delete the heading and notes without a message.
- A `loop` no longer ends as a success when a sequential child, a `--check`, or the
  aggregate child replaced, edited, or deleted its staged executable (`$TASKRAIL`). It
  reports `executable_changed` once and releases the mutation lock. Before, it could
  exit 0 with no violation and leave the lock behind, or blame the next task. A loop
  that cannot release its lock now fails too and says what to do about it.
- A missing verification report, or an unrelated one left by another branch, no
  longer makes a repository invalid. Before, a parallel `loop` could end as
  `batch_pass` and leave a source that `validate` and the next `loop` rejected.
- `loop` no longer rejects finished work because the child verified the task again
  or the task had failed verification before it was completed. A pass followed by a
  failed audit now ends as `completed_audit_fail`.
- `loop` with `--parallel` above one now refuses a larger `--max-iterations` with
  `invalid_arguments`, also in a dry run. Before, it silently ran one batch and
  ignored the rest of the budget.
- A parallel `loop` now reports the next eligible task outside its batch as
  `remaining_task` and in the terminal report. Before, both left it out. After a
  review delivery that merged tasks, `next_action` also says to bring the merge
  into the local branch first, because another loop would run those tasks again.
- A `--json` command now reports an unknown flag or a malformed flag value as an
  `invalid_arguments` envelope even when the mistake comes before `--json`. Before,
  it printed only text to stderr.
- `next`, `status`, `validate`, and `stats` now refuse extra arguments. Before, they
  ignored them, and `next` still wrote `STATE.md`.
- `init` and `coverage` now refuse extra arguments too. Before, `init sub/dir`
  initialized the current directory and exited 0.
- A mistyped subcommand of `task`, `task loop`, `task dependency`, `lock`, `review`,
  `local`, or `completion`, such as `task lsit`, now fails and names the unknown
  word. Before, it printed help and exited 0. With `--json` after the word, the
  error now names the word instead of the flag, also for `spec` and `prompt`.
- `loop --json -- <command>` and `loop --dry-run --json -- <command>` now print an
  `invalid_arguments` envelope. Before, they printed only text to stderr.
- On macOS, `loop` no longer sometimes reports a passing `--check` as failed when
  the check exits without reading its standard input.
- On macOS, `loop` no longer sometimes reports a containment failure when a child
  or check exits at once. Before, this could fail a passing check and stop a
  parallel batch before it published its finished tasks.
- `loop` now prints why it stopped, what it left behind, and what to do next, even
  when the result file cannot be written. Before, it printed only the outcome.
- An interrupted `loop` now starts nothing new and says that it was interrupted.
  Before, it could still launch the next child or check, publish a batch, and
  report finished tasks, the check, or the aggregate child as failed.
- Parallel loops now count each worker child that ran in `iterations_completed` and
  in the terminal report, whether or not its task was published. Before, both
  always showed 0.
- `loop --result-file` documents and the terminal report now give a reason for every
  failed loop. Before, a child that left its task blocked or unfinished, a failed
  selection of the next task, a pending recovery, or an interrupt after a child
  had succeeded could go unexplained. An interrupt while the loop selects its next
  task now ends it as `child_failed` instead of `no_work` or `iteration_limit`, and
  so does one that arrives after a parallel batch has failed to publish anything
  but before it cleans up.
- Parallel loops now read the source again when a batch publishes nothing, so
  `git` and `source_drift` show changes made meanwhile. A source that cannot be
  read is reported as `postflight_evidence_missing`. Before, it counted as changed
  or still looked clean.
- `taskrail validate` now lists every violation in human output. Before, it printed
  only `state invalid`, and the reasons appeared only with `--json`.
- `loop` now refuses an empty `--result-file` value, for example from an unset
  shell variable. Before, it ran without writing a result file.
- `loop` now refuses an empty `--allow-prompt-override-sha256` value with
  `invalid_arguments`. Before, it ignored the flag and ran with built-in prompts.
- `loop` now writes argument refusals, such as an empty `--check` or a missing
  child command, to a valid `--result-file`. Before, it only printed them. An
  unusable result file is now reported before a refused argument.
- `loop` now also writes a flag it cannot parse, such as an unknown flag or
  `--timeout abc`, to a valid `--result-file`, whichever comes first. Before, it
  only printed the error. If that file is unusable, the error names both the file
  and the flag, and `--json` still prints the envelope of the flag error. The same
  now holds for a refused argument such as an empty `--check`.
- `loop` no longer sets up local storage in a repository without Taskrail before
  it refuses an empty `--allow-prompt-override-sha256`, a `--check` that cannot be
  resolved, or parallel review delivery without `--review-protocol`.
- Executing `loop --delivery review` without `--timeout` always refuses with
  `invalid_arguments`. Before, it refused with `unsupported` when
  `--review-protocol` was missing too, and only the next run named `--timeout`.
- Parallel loops now ignore exported variables that point Git at a repository,
  such as `GIT_DIR`. Before, workers could commit to the source branch.
- Sequential loops now refuse with `git_state` when an exported variable such as
  `GIT_DIR` directs Git elsewhere. Before, children could commit there.
- On Linux, `loop` no longer waits about 20 seconds and reports survivors when
  only exited processes remain in a child's process group, as in a container
  whose PID 1 never reaps orphans.
- `loop --result-file` documents now match the published schema: `storage` uses
  `mode` and `root`, `validation` covers only the repository, lists are sorted
  and never `null`, and a child that cannot start or read its input says why.
- Loops now refuse an unauthorized or unrenderable replacement prompt before
  every child, including later iterations and parallel workers.
- `loop` no longer switches to the built-in prompt when an authorized replacement
  is deleted between two tasks or is an ignored file that parallel clones lack.
  The affected child does not start, and `prompt_changed` says why.
- `loop --result-file` now recognizes a repository destination by directory
  identity, so a different letter case on a case-insensitive filesystem or a
  bind mount of a repository directory is refused. Before, the file could dirty
  a worktree already reported clean. The refusal of a path through a symbolic
  link, such as `/tmp` on macOS, now names the link.
- `loop --result-file` now refuses a destination inside the repository even when
  Taskrail cannot load that repository, for example because of an unsupported
  `layout_version`. Before, it wrote the error envelope into the worktree or
  `.git`. An outside destination still receives the original error. If Taskrail
  cannot tell where the repository or its Git directory is, it refuses every
  destination.
- Parallel loops now run repository validation on the exact tree of every replayed
  candidate before its integration commit, including one resolved by a conflict
  child. An invalid candidate, or one that leaves planning files, specs, or
  config unstaged, becomes `integration_failed` with the reason. Before, such a
  candidate could be committed.
- Parallel rollback now rebuilds the integration clone's worktree, so ignored and
  other untracked files of a rejected candidate no longer reach the next one, and
  it never follows a redirected worktree or replaced clone path. Later candidates
  are still considered, unless the rollback cannot be verified or a conflict
  child changed Git configuration; then the batch stops without publication.
- Parallel loops now recreate the integration clone, including its `.git`
  directory, for every candidate, the aggregate child, the final check, and
  publication. Before, state left there by a conflict child or check could change
  later commits: a replace ref could drop an accepted candidate's change,
  `.git/info/attributes` could merge a conflict silently, a hook could add files
  after validation, and a changed `FETCH_HEAD` gave a commit the wrong author and
  message. An integration commit whose tree or metadata differs from what was
  validated is now `integration_failed`, including when your own global Git hook
  changes it. Only what a conflict child staged is kept, and the batch stops
  without publication if the clone cannot be recreated.
- A parallel batch that fails because of its integration clone, an aggregate
  pre-check, the aggregate child, or the final check now reports a coded
  violation. Before, it could end as `batch_failed` with no reason.
- `validate`, `task loop list`, and `loop --dry-run` now accept a task
  completed after an earlier verification. The earlier result stays in
  repository history without verifying the new completion.
- `STATE.md` no longer reports `Status: blocked` because of blocked tasks whose
  `spec_ref` points away from the active spec. `complete`, `block`, `unblock`,
  and `task release` now derive the idle status summary and `Resolve blocker
  on …` next action only from active-spec blockers, matching `next`'s
  active-spec selection. Away-from-spec blockers stay listed under
  `## Blockers` with their reasons, and human `taskrail status` marks them
  `(away from active spec)`.
- `spec activate`, `task repoint`, and `repair --apply` now recompute that idle
  status when no task is active, so activating a spec or moving a blocked task
  never leaves `STATE.md` reading `blocked` on another spec's blocker. They
  replace `next_action` only when it points at a blocker or the state newly
  becomes blocked, keeping pointers `next` and `verify` wrote. Run
  `taskrail repair --apply` once to fix a `STATE.md` an older release wrote.
- `task rename` now moves a blocked task's `STATE.md` blockers entry, with its
  reason, and a `Resolve blocker on …` next action to the new id, and for the
  active task an `Implement … and run targeted tests` or `Continue task …` next
  action. Before, they kept the old id, so `unblock` could not clear the entry
  and the next action named a task that no longer existed.
- `taskrail-import` and `taskrail-retrofit` no longer promise a future direct-model
  adapter. Semantic work stays with the agent; the binary remains deterministic
  and provider-neutral.
- `autonomous-manual-test` exercises the adopting product's acceptance criteria
  in the repository's documented test modes, with a temporary sandbox fallback,
  instead of defaulting to Taskrail command flows. One no-commit rule covers
  both ephemeral evidence and temporary test code; cleanup and safety boundaries
  remain explicit.
- `autonomous-task` and `autonomous-backlog` follow the adopting repository's
  manual-testing policy, including requirements for non-visible changes. Without
  a repository policy, manual testing remains required for visible workflow
  behavior rather than every task.
- Skill-eval prompts name the conditions their fixtures actually establish,
  including missing-input and no-op boundaries, rather than requesting
  unsupported positive or recovery flows. Loop fixtures explicitly allow their
  dry-run subject; disposable setup tests check every registered case.
- Skill-eval human review questions refer to the actual agent transcript,
  rather than a stubbed transcript, including the spec-review comparisons.
- Maintainer skill evaluations give each executed arm its own workspace, without
  `seed.json` and with only its own `taskrail` on the supplied `PATH`. Callers
  supply both binaries and skill packages; a digest mismatch or a harness file
  in the setup facts stops the run.
- Maintainer skill evaluations record what changed in an arm's repository while
  the agent ran, including local storage, ignored files, and ignore rules. An
  adapter that does not use the new observation is recorded as not observed.
- Maintainer skill evaluations fail an arm whose agent commits, amends, switches
  branches, or creates, moves, or deletes a ref. `git-managed-paths-only` and
  `git-publication-only` also fail if the adapter bypassed `ObserveAgent`.
- Sequential `taskrail loop` children can each complete and verify a task in one
  invocation without colliding on the prior child's verification identity.
- `taskrail loop` gives each staged executable a unique hash-prefixed path, so
  an abruptly killed coordinator's leftover copy no longer blocks a later run
  with the same binary after guarded lock recovery. Cleanup remains limited to
  its own identity-checked copy; guarded manual leftover removal is documented.
- An orphaned `taskrail loop` child can no longer record task transitions after
  its coordinator is killed: delegated writers refuse with
  `delegated_write_refused` once the lock owner is provably dead on the same
  host. On Linux and macOS a watcher also kills the child's process group,
  including that of a `--check` executable or review adapter. Descendants that
  left the group can keep running; `docs/loop.md` lists the limits per platform.
- `import --apply`, `init`, `retrofit --apply`, and `local promote --apply` now
  refuse with `delegated_write_refused` when run with a loop child's environment,
  even after the dead coordinator's lock is cleared. Before, an orphaned child
  could still write tracked state through them.
- `taskrail loop --timeout` now bounds a child whose detached descendant keeps
  its output pipes open. The coordinator closes its pipe ends about 10 seconds
  after the deadline and reports the timeout as a failure: `child_failed` with
  the `timeout` process violation for a task child. Before, it waited for the
  descendant, possibly forever, while using a full CPU core. The same bound
  applies after an interrupt.
- A parallel batch now stops without publishing when a conflict child or
  candidate check may have left a process running, and reports why.
- On macOS, `taskrail loop` no longer reports `containment_failed` for a child
  that exited without reading a large prompt.
- Parallel `taskrail loop` retains aggregate-passed but unpublished integration
  workspaces under `failure` and `always`, reports unpublished tasks as pending,
  and warns about lost work when `never` removes the workspaces.
- Parallel `taskrail loop` rejects conflict children that move HEAD or leave
  unmerged paths, restores the prior integration head, and retains each conflict
  child's truthful outcome. Failed candidate bytes and task status stay
  unpublished without discarding independent successes.
- Parallel `taskrail loop` integration commits now stage the reprojected
  `STATE.md`, keeping published task counts current after each accepted worker.
- `taskrail loop` accepts canonical selected-task start, complete, and block
  writes without verification metadata. A committed unverified completion now
  reaches `completed_unverified` instead of an integrity refusal; protected task
  metadata and body contracts remain frozen.
- `taskrail loop` reports a failed or interrupted child with unchanged HEAD as
  `child_failed`, even when the tree is clean. Integrity violations still take
  precedence as `invalid_postflight`.
- Packaged skills state task-sizing criteria and the semantic gap-analysis
  rationale without requiring Taskrail's development tasks or product specs.
- Packaged `autonomous-recovery` delegates to the installed `taskrail-repair`
  procedure instead of maintaining a second mechanical recovery recipe. Both
  entry points retain freshness, reviewed dry-run, revalidation, and refusal
  boundaries; generated-state merge recovery uses the same procedure.
- Maintainer skill-evaluation stages now seal artifact-root and ancestor
  identities. Resume and optional stage-pinned baseline adoption refuse replaced
  namespaces, including byte-identical copies and renamed trees. Executed arms
  use pinned absolute paths and refuse relative-root rebasing after an adapter
  changes directory. Legacy stages and IDs-only raw-copy adoption retain their
  documented, weaker historical-identity guarantees without silent re-pinning.
- `taskrail local status` (and every other local-mode command) no longer
  refuses a repository whose committed `specs/`, `planning/`, or
  `.taskrail/prompts/` roots exist only as empty directories left by a
  rolled-back `local promote --apply`. The rollback restores the local
  semantic, artifact, and runtime bytes and the managed exclusions, and the
  empty scaffolding directories the failed transaction created are no longer
  mistaken for committed Taskrail content; a committed root that holds any
  file, symlink, or special entry still refuses local discovery with the
  existing mixed-state error.
- `taskrail init` — the starter `specs/v0.1.0.md` is written flush-left and
  now exposes a coverable `summary` area, so a fresh repository's
  `spec show --anchors` listing and `coverage` agree and
  `coverage --area summary` is accepted instead of rejected while its error
  points back at the advertised anchor; existing specs are left unchanged.
- Maintainer skill evaluations no longer manufacture a paired comparison the
  evidence cannot support. A baseline arm is required only when both the skill
  and the case's storage mode existed in v0.4.0, and a baseline-required scenario
  is checked against a maintainer-owned v0.4.0 command surface: local storage and
  `task show` never shipped there, so those arms failed for lacking a command and
  every pairing read as candidate improvement. That release also answers an
  unknown subcommand with its parent's help and exit code zero, so an unchecked
  probe would have graded `pass` while observing nothing at all.
- A skill whose contract is to transition tracked work or publish a durable
  review bundle is no longer graded as leaving a dirty worktree. The blanket
  `git-worktree-clean` assertion failed such a skill for producing its own
  required output, and passed only when a run happened not to reach that step,
  so the grade varied by run rather than describing the skill. The new
  `git-managed-paths-only` predicate instead requires every changed path to lie
  under the managed planning directory, with an unmoved `HEAD`, an unchanged ref
  listing, and an actually observed path listing — an unobserved listing fails
  rather than reading as an unchanged tree. `git-publication-only` is narrowed to
  unchanged tracked bytes and kept alongside it for the review skills, so a skill
  that only publishes cannot rewrite the bytes it reviewed.
- A v0.4.0 baseline arm is no longer graded as failing validation for predating
  the common JSON envelope. `taskrail-validation-pass` reads the wrapped v0.5
  `result` object and falls back to the bare v0.4.0 body only for a baseline arm,
  so the predicate measures the validation verdict rather than the envelope the
  release happened to emit.
- `taskrail lock status` now reports the held lock and its `--take-over-lock` and
  `--expect-sha256` operands for every retained transaction state, instead of
  refusing with `recovery_pending`. `recover --apply` refuses an abandoned lock
  and names those operands as the remedy, but status withheld them for any fence
  it could not classify as a canonical journal directory — including the
  `<id>.preparing.json` and `<id>.clearing.json` markers an interrupted durable
  writer ordinarily leaves — so each command sent the operator to the other and
  the documented way out was closed. Status still publishes only the lock file's
  own bytes, and the takeover interlock is unchanged: a stale digest, an unknown
  lock id, or a provably live owner still refuses.
- `taskrail init --apply --confirm-quiescent` and `taskrail recover <id> --apply`
  now complete on a repository holding several hundred tracked files in one
  directory. Durable observation re-listed a directory once per file it checked
  and re-observed a whole directory once per transaction member, so a layout
  upgrade of a few hundred task files never finished. Alias strictness is
  unchanged: a name that case- or NFC-folds onto an existing entry is still
  refused, wherever it sits in byte order.
- A repository upgraded to layout 2 is no longer reported invalid by its own
  binary. The state schema is now layout-conditioned: layout 2 reads, validates,
  and writes `STATE.md` at state schema 2, and layout 1 keeps schema 1. Schema 2
  drops the `continuation_notes` frontmatter field and the rendered `## Notes`
  section, and reintroducing either is reported as a validation violation rather
  than silently erased by the next writer. Fresh layout-2 initialization writes
  schema 2 directly and seeds no continuation prose. Previously `validate` and
  every lifecycle writer on an upgraded repository reported
  `state schema_version must be 1`, leaving validation-gated callers permanently
  red.
- `taskrail loop --help` now describes the command as executing rather than
  previewing. The default invocation launches one external child process per
  selected task, and `--dry-run` is named as the preview-only mode; `--parallel`
  reads as a count of concurrently executed isolated tasks and states the
  parallel blast radius per delivery mode (clones and committed-storage
  requirement always, integration commits and the attached-branch fast-forward
  under `--delivery local`, caller-owned adapter publish/merge under
  `--delivery review`), source-checkout execution is called out as unsupported,
  and the usage line shows the required `-- <command>`. Help text only: no flag,
  default, or machine-result change.
- `taskrail-decompose` now treats repository initialization and layout migration
  as caller-owned preconditions, stopping without mutation when its required
  layout, active spec, validation, or published review inputs are unavailable.
- Maintainer skill-evaluation reports now bind `tested_head` to a full SHA-1 or
  SHA-256 Git object ID while keeping content and executable digests strictly
  SHA-256.
- Maintainer skill-evaluation cases now initialize real temporary Git and
  Taskrail repositories, execute only documented commands, and grade canonical
  command, validation, and mutation facts rather than assertion labels.
- Maintainer skill-evaluation scenarios now establish the repository state their
  prompts claim: every case commits a real `HEAD` and creates a tracked-work
  subject during setup, so a committed case no longer runs in an unborn
  repository full of untracked seed files and a positive request no longer
  degrades into a passing refusal over a missing subject. A case that does not is
  refused before any provider is invoked, a failed setup action now grades the
  arm `fail`, and `git-worktree-clean` now requires an actually empty worktree
  instead of an unchanged dirty one.
- Maintainer skill-evaluation runs now fail closed on an unexpected adapter
  error. Only an arm the caller explicitly reports as unavailable leaves the run
  incomplete; any other adapter failure now names its case, arm, and cause
  instead of silently reducing the staged arm count.
- Maintainer skill-evaluation sandbox digests now ignore a sandbox's own `.git`
  directory. Git rewrites its internals on its own schedule — auto maintenance
  after a commit creates and removes `.git/objects/maintenance.lock` — so
  walking them raced with Git and failed an arm on a path that existed a moment
  earlier. Worktree content stays covered, and Git state is still observed
  through the separate `git status` digests.
- The contributor binary freshness guard (`task taskrail:check`) no longer
  reports an unchanged binary as stale. Both `taskrail` build sites now pass
  `-buildvcs=false`, so Go's `vcs.revision`/`vcs.time`/`vcs.modified` stamps —
  which `-trimpath` does not strip — can no longer change the compared bytes
  when HEAD moves or the worktree merely becomes dirty. A genuine source change
  still fails the guard.
- The mise Go pin guard now compares release lines instead of whole version
  strings. `go.mod`'s directive is a minimum and mise's pin floats within its
  patch line, so the two never described the same value; whole-string equality
  only held while both files spelled the version identically, and any `go get`
  that rewrote the directive to its canonical `1.26.0` form failed CI while
  nothing had drifted. A real release-line mismatch still fails.
- Verification validation now accepts absent producer-local predecessor
  artifacts in fresh clones while still rejecting malformed or contradictory
  predecessor evidence that is locally available.
- Review-adapter delivery now requires an external `--result-file` before any
  repository, workspace, or adapter activity, preserving its terminal outcome
  after the foreground run.
- Post-spec review findings now use disjoint `CONS-`, `GAPS-`, `ADDS-`, and
  `ADV-` lens namespaces, so independently produced observations cannot collide
  when their bundle is published.
- The skill-evaluation `git-managed-paths-only` predicate now requires a
  changed path to clean to the managed planning directory or beneath it
  instead of merely carrying its prefix, so lexically prefixed escapes like
  `planning/../README.md` grade `fail` for both executed and adopted arms.
- Imported tasks now consistently use the outcome-focused scaffold and remain
  implicitly held. Reviewed decomposition enforces ordered exact body sections,
  preserves body bytes, and ships complete author/reviewer and digest-bound skill
  guidance while legacy ImportDraft v1 remains schema-compatible.
- `task author` now validates slash-delimited repository proposal paths
  consistently on Windows, including the intended rejection of ignored artifact
  paths as invalid proposals.
- Parallel local delivery now preserves candidate commit identity without Git
  user configuration, accepts filesystem-equivalent delegated repository roots,
  and exercises its native child flow across the CI platform matrix.
- Parallel local publication now requires a read-only aggregate attestation of
  the exact integration head, rechecks source drift after fetch, and reports an
  observed interrupted fast-forward for deliberate operator recovery rather than
  retrying or overwriting source state.
- Delegated loop lifecycle writers now authenticate the loop's one canonical
  task-scoped grant before narrowing to each command's exact task fields and
  transaction paths. One child token can therefore safely cover `start`,
  `complete`, `block`, and verification with a runtime-generated destination.
- Maintainer skill-evaluation executed arms now fail closed when an untrusted
  adapter relocates the raw root during its own run. After the adapter returns,
  confinement is re-verified before any outcome receipt, grade, or digest is
  recorded: a raw-root ancestor component replaced with a symlink or
  non-directory, and a replaced artifact root or any ancestor above it (whether
  swapped by copy or by an inode-preserving rename), is refused with the arm
  named, so evidence from a relocated namespace is never accepted, sealed, or
  published. The refusal is detection, not prevention: bytes an adapter already
  wrote after a swap are neither stopped nor rolled back, and the refusal
  wording and tests state that boundary. Legitimate roots with real, missing, or
  caller-stable symlinked ancestors, and the existing adoption, resume, report,
  and digest shapes, are unchanged.

### Added

- Maintainer skill evaluations can now publish the committed release report
  through resume. `PublishSkillEvalReport` reads a sealed `stage.json` plus an
  answers file holding the overall `human_review` and each case's `comparison`
  and `human_review`, reconstructs the staging run's input from explicitly
  caller-supplied current bindings — the tested head, the product snapshot,
  the two bound executables, and the current candidate and baseline skill
  digests — plus the current registry and the current raw trees, and writes
  the canonical report to
  `<planning-dir>/reviews/skill-evals/v0.5.0/<session-id>/report.json`. The
  driver re-reads the current executable bytes and recomputes the fixtures
  digest itself, so no binding is echoed back from the stage under validation;
  only staging-run records a current tree cannot recompute (session,
  timestamp, identities, deterministic checks) come from the seal. No adapter
  arm is invoked, so a maintainer stages once, answers the worksheet across
  any number of sittings, and resumes without re-running a single arm; a stage
  whose bindings no longer match the current snapshot, executables, skills,
  fixtures, registry, or raw trees is refused and nothing is written. The
  driver validates the answers itself before any write: an answers file that
  omits a staged case, names an unregistered one, or supplies a comparison the
  case's staged completeness does not permit fails loudly — `Resume` alone
  would silently override such a comparison with `inconclusive`. Republishing
  the same stage and answers writes byte-identical output. The caller must
  supply current per-skill digests covering every registry skill; a binding
  set that does not cover every registry skill is refused rather than
  inferred from the stage.
- Maintainer skill-evaluation baseline arms can now be adopted from evidence a
  prior session already staged. `SkillEvalRunInput` carries an explicitly
  enumerated list of baseline-required case IDs; for those cases `Execute`
  skips the adapter, re-derives the deterministic grade from the staged tree's
  canonical facts receipt through the case's own assertion-to-action
  predicates, and recomputes `raw_sha256` over that tree, producing a run
  record indistinguishable in the report from an executed arm. Every executed
  arm now also records its adapter-declared outcome in a canonical
  runner-written `outcome.json` receipt inside its raw tree, covered by the
  arm's raw digest, and adoption preserves the outcome that receipt records:
  reuse never upgrades a result just because the saved checks pass, so an
  originally incomplete or failed baseline arm stays that way. Adoption is
  opt-in and verified, never trusted: an unregistered, non-baseline, duplicate,
  missing, empty, noncanonical, or unconfined staged tree (one whose path from
  the artifact root traverses a symlinked or non-directory ancestor
  component), or a staged tree whose outcome receipt is missing, noncanonical,
  or unsupported, fails the run loudly, and stage resume re-checks that
  confinement; adopted facts grade through the same predicates as executed
  facts, candidate arms are never adoptable, and the strict report schema,
  digest preimages, and outcome precedence are unchanged. Executed arms are
  confinement-checked too: an arm whose raw-root path from the artifact root
  traverses a symlinked or non-directory ancestor component is refused, with
  the arm named, before the adapter is invoked or any evidence is written,
  so an unconfined root can no longer direct an executed arm's raw evidence
  outside the session's artifact tree at execution time. A release-gate
  re-run no longer spends roughly a quarter of its provider time reproducing
  byte-identical baseline evidence.
- Taskrail's repository layout is now `2`, and every v0.5 semantic writer
  requires it. Lifecycle (`next`, `start`, `complete`, `block`, `unblock`,
  `verify`, `task release`), task mutation (`task new|author|rename|repoint`,
  `task dependency add|remove`, `task loop allow|hold`), the structural writers
  (`spec add`, `spec activate`, `repair`), `import --apply`, `review publish`,
  and `loop` execution now refuse a layout-1 repository with
  `incompatible_layout` before writing a byte, naming
  `taskrail init --apply --confirm-quiescent` as the remedy. This closes a
  silent erasure: a layout-1 repository accepted v0.5 writes, and a v0.4.0
  binary then rewrote the same task frontmatter from its own struct and dropped
  `loop_policy` and `loop_reason`. Read-only commands and the init migration
  still work at layout 1, so an un-upgraded repository stays fully inspectable.
  Fresh `init` and `retrofit` publish the strict five-key marker
  (`layout_version`, `specs_dir`, `planning_dir`, `storage_mode`,
  `implementation_review_max_rounds`) and schema-2 `STATE.md` directly. Three
  gaps in that boundary are fixed with it: `import --apply` given a legacy
  ImportDraft v1 was ungated and created tasks and rewrote `STATE.md` on a
  layout-1 repository; `retrofit` published a zero-byte `.taskrail/config.yml`
  plus schema-1 state, so a retrofitted repository was refused by its own `init`
  with `parse layout marker: EOF`; and `retrofit` did not refresh the layout it
  had just published, so the same process refused its own next write as
  `incompatible_layout`.

- Maintainer skill evaluations now use case-specific executable sandbox actions,
  raw-receipt-bound mechanical oracles, and portable sealed stage evidence for
  asynchronous human review. New skills use explicit candidate-only comparisons
  rather than fabricated baseline results.
- Added `taskrail local promote [--apply] [--with-skills] [--json]`. Its default preview reports
  the complete local-to-committed semantic candidate without mutation; apply
  uses one recoverable transaction to publish exact specs, planning, prompts,
  and the committed marker while removing only matching local semantic bytes.
  The same transaction adds the `.gitignore` block for `planning/artifacts/` that
  `init` writes, and the preview names it.
  Local artifacts and runtime data remain private. Explicit `--with-skills`
  makes only validated unchanged managed skill copies visible by removing their
  exact exclusions, including after semantic promotion; it never rewrites skill
  bytes or creates a Git commit.
- Skill-evaluation reports now support an explicit, strict `waived` outcome for
  missing behavioral evidence only when all deterministic checks pass. Waivers
  bind the exact incomplete skills and cases, disclose residual risk and
  compensating evidence, and require a release-note follow-up.
- Added the provider-neutral `taskrail-sdd-handoff` packaged skill. It inspects an
  operator-selected, already reviewed OpenSpec or Spec Kit artifact set by content,
  stops on ambiguous evidence, and routes only advisory proposals into existing
  spec, import, and decomposition workflows without applying or synchronizing
  source artifacts.
- Added the `taskrail-workflow-adversarial` packaged skill for one bounded,
  sandboxed post-implementation review. First-run prompt rendering now accepts
  only the absent canonical workflow memory path; publication remains the sole
  writer of strict report and derived index evidence.
- `review publish --type workflow --proposal <dir>` publishes a staged workflow report
  and its derived `INDEX.json` as one recoverable pair, in committed and local storage.
  It refuses a changed spec, `HEAD`, product tree (all files except `planning/reviews/`),
  or prior memory.
- Added the `taskrail-task-review` packaged skill and its v1 prompt. It resolves
  one tracked task, its referenced specification, dependencies, and related
  context into one strict digest-bound advisory review proposal, then publishes
  immutable evidence through `review publish --type task` without directly
  changing task state.
- `taskrail stats --active-spec` now reports active-spec task metrics and graphs
  with explicit scoped JSON metadata, malformed-reference diagnostics, off-spec
  dependency context, and synthetic missing dependency nodes. Validation now
  rejects noncanonical, mismatched, or symlinked active spec paths.
- `taskrail task author <task-id> --body <proposal> --expect-sha256 <digest>`
  now applies a reviewed three-section task body only after a digest-bound,
  locked compare-and-swap. It preserves task frontmatter, H1, Implementation
  Notes, and `STATE.md`; dry runs return the exact candidate digest and diff.
- `taskrail task loop allow|hold <task-id> --reason <reason>` and
  `taskrail task loop clear <task-id>` now atomically manage task-local
  unattended policy for `todo` and `blocked` tasks. Dry runs return the same
  prior and candidate policy report without writing; delegated loop children
  are refused and clearing restores the deterministic implicit hold.
- Added the provider-neutral `taskrail-loop` packaged skill for one confirmed,
  bounded loop invocation. It supervises structured dry-run, result-file,
  recovery, and caller-owned adapter evidence without gaining coordinator or
  Git authority.
- Parallel loop delivery now supports an explicit caller-owned review adapter.
  Taskrail exchanges one strict provider-neutral JSON request/result per branch,
  change, inspection, update, or merge operation without embedding credentials,
  provider clients, or provider-specific review state.
- `lock status` now remains read-only under a valid recovery fence, and
  `recover --take-over-lock <id> --expect-sha256 <digest>` can explicitly take
  over that exact abandoned transaction lock before applying recovery.
- `taskrail loop --result-file <path>` now publishes one terminal schema-1
  envelope to an absent external file while child output continues streaming.
  Publication rejects repository, Git, symlinked, replaced, and existing
  destinations without overwriting files or dirtying the repository.
- `taskrail loop --parallel <n>` now delivers a frozen, dependency-ready
  committed-storage frontier through concurrent private shallow clones and a
  serial local integration clone. Only verified aggregate results fast-forward
  the source branch; failed workers are not retried and may be retained for
  inspection under the configured workspace policy.
- `taskrail loop --dry-run [--json]` now selects the highest-ranked explicitly
  allowed active-spec task without launching a child or changing repository
  state. It reports frozen prompt bytes and hashes, review and delivery facts,
  and requires an exact template SHA-256 authorization for replacements.
- `taskrail task release <task-id> --reason <text>` now safely returns one
  consistently pointed-to interrupted `in_progress` task to `todo`. Its dry run
  and apply report exact task candidate digests, preserve task-local metadata and
  history, append a portable recovery note, and transactionally reproject active
  state without fabricating blocker or cancellation history.
- `taskrail task loop list [--json]` now reports every decodable task's
  effective loop policy, held dependency closure, and unattended eligibility in
  stable ID order. Invalid repositories return deterministic partial rows and
  path-bearing violations without changing task files, `STATE.md`, or ordinary
  lifecycle selection.
- `review publish --type spec` now validates one ignored, manifest-bound
  four-lens proposal against an exact selected spec digest before previewing or
  atomically publishing all five unchanged JSON files into an absent durable
  spec-review session. Apply rechecks proposal, spec, configuration, and
  destination identities under the repository writer lock without editing the
  reviewed spec.
- `review publish --type decomposition` now validates a complete one- or
  two-pass reviewed draft/trace bundle against exact selected-spec and published
  post-spec-review snapshots before atomically preserving every selected JSON
  file in an absent durable session directory. It rejects stale, malformed, or
  cross-type inputs without changing planning state.
- `review publish --type task` now validates one ignored task-review proposal
  against exact task and spec digests before previewing or atomically publishing
  its unchanged `review.json` into an absent durable review session. Apply
  rechecks proposal, subject, configuration, and destination identities under
  the repository writer lock without mutating tracked-work lifecycle state.
- `taskrail task show <task-id>` now returns the exact persisted Markdown for
  one exact task ID through the active storage context. Text preserves the task
  bytes; `--json` returns its logical path, content, and SHA-256 digest without
  exposing local-overlay paths or changing repository state.
- Read-only `prompt list` and `prompt show` now expose the ordered v1 embedded
  workflow-prompt catalog through text and common-envelope JSON. Complete
  committed replacements under `.taskrail/prompts/v1/` are validated before
  use, reported separately from their exact template digests, and can be
  bypassed explicitly with `prompt show --builtin`; init never materializes
  prompt files.
- `verify` now publishes a fresh stable verification ID and direct predecessor
  across its JSON result, reports, task metadata and note, state projection, and
  identity-named artifact directory. Validation rejects broken report chains or
  mismatched published surfaces.
- Fresh `taskrail init --local` now creates the ignored local
  `planning/tasks` directory as part of initialization, so an empty local task
  corpus is immediately usable by readers, structural writers, and task
  authoring without creating committed planning state.
- Legacy `taskrail import --apply` now builds its complete spec, task, and
  `STATE.md` candidate under the repository mutation lock and publishes it
  through one normal transaction. Source or destination races refuse with
  `write_conflict`; handled failures roll back unchanged candidates and retain
  common conflict evidence instead of returning a partial-success result.
- Fresh/adopted `taskrail init` and `taskrail retrofit --apply` now publish
  their complete marker, scaffold, note, and optional skill sets through one
  repository-locked normal transaction. Concurrent destination or source edits
  refuse with `write_conflict`, handled publication failures restore original
  bytes without overwriting external edits, and previews recheck their inputs
  while remaining free of lock and transaction artifacts.
- The inherited task mutation writers now publish through one locked normal
  transaction each: `task new`, `task rename`, `task repoint`, and
  `task dependency add|remove` acquire the repository mutation lock, snapshot
  their complete consumed and collision set, validate the full candidate
  ledger before the first write, and publish only their declared task and
  state files. A concurrent edit to any file they read or write refuses with
  `write_conflict` instead of being overwritten, a handled publication failure
  rolls every published byte back, unrelated task files are never re-encoded,
  and a delegated loop child invoking any of these commands is refused.
- `task rename` publishes its coupled move by filesystem operations rather
  than `git mv`: nothing is staged through the Git index, the old file's
  removal and the renamed file's creation publish (and roll back) as one unit
  alongside each rewritten inbound dependency reference and the re-projected
  `STATE.md`. Renaming also preserves every other byte of the written task
  files — including frontmatter fields no Taskrail struct models — instead of
  re-encoding them, and healing a filename/id drift onto the task's own
  current filename publishes one replacement rather than a remove-plus-create
  of the same path. Rename and repoint `--dry-run` remain read-only previews
  and no longer require a free mutation lock.
  A killed rename leaves the old file, the new one, or both, each complete;
  `docs/commands.md` says how to finish it.
- `taskrail init` on a layout 1 repository now reports a complete, read-only
  layout 2 upgrade preview (`migration_preview`, `from_version` 1,
  `to_version` 2): the validated candidate paths (marker, schema-2 state,
  byte-preserved task files, notes sidecar), committed storage mode, the
  default broad review-round maximum, every decoded continuation note in order
  with its applicable `extract`/`drop` choices, each installed skill's
  classification, and the candidate's validation outcome — without changing
  repository bytes. `init --apply` for the upgrade validates every operator
  gate first — `--confirm-quiescent`, the continuation-note selection the
  source makes applicable (unnecessary or already-schema-2 selections are
  refused), and the combined `--with-skills --force` whenever stamped skill
  copies require normalization — before publishing through the durable
  migration fence described below. Legacy `AUTONOMY.tsv` entries at the
  configured planning path refuse the upgrade as `unsupported` with
  `task loop` guidance, and the flagless preview keeps
  `init --with-skills` on a layout 1 repository served by the current layout
  so skill installation is unchanged.
- A fully gated `taskrail init --apply` now publishes the exact previewed
  layout 2 candidate through one durable, recoverable transaction: the marker
  is fenced as layout 2 (with a `migration_fence` naming the transaction id)
  after the originals are recorded and before any task, state, note, or skill
  byte changes, the complete candidate publishes and post-validates, and the
  strict final marker replaces the fence as the transaction's last operation.
  The applied `InitResult` reports the same candidate paths and decisions the
  preview reported, records the chosen continuation-note disposition, and
  directs downgrade through complete Git reversion of the upgrade. Handled
  failures roll every candidate-written byte back before restoring the
  original marker; an interruption leaves the fence and the retained
  transaction, every other command refuses (`recovery_pending` while the
  transaction is retained, `migration_in_progress` naming `taskrail recover`
  otherwise), and `taskrail recover` derives the single safe restore, accept,
  or clear action — completing an interrupted migration's final marker from
  retained transaction evidence.
- `taskrail recover <transaction-id> [--apply] [--json]` is the one command the
  recovery admission fence admits: it previews the single mechanically safe
  action a retained durable transaction derives (`restore_original`,
  `accept_candidate`, or `clear_fence`) from journal evidence plus the complete
  current snapshot set, and `--apply` performs exactly that action. It acquires
  the mutation lock naming the transaction (any holder refuses `lock_held`),
  refuses unexpected or substituted bytes with `write_conflict` while preserving
  every byte and the typed snapshot evidence, and requires the owning command's
  registered validator before accepting a candidate. It publishes the v0.5
  envelope as `RecoverResult`.
- `taskrail lock status` inspects the repository mutation lock read-only
  (absence, or exact owner metadata and raw-file digest) in Git and non-Git
  repositories, and `taskrail lock clear <lock-id> --expect-sha256 <digest>`
  removes exactly the observed stale lock — refusing a changed lock, a
  provably live same-host owner, and ever touching retained transaction data.
  Neither command exposes a delegation token; both publish the v0.5 envelope.
- `taskrail task dependency add|remove <task-id> <dependency-id>` edits one
  exact-ID edge transactionally; `--dry-run` previews the validated candidate.
- `taskrail init` and `retrofit --apply` create `planning/NOTES.md` for
  human-owned context when absent; an existing file is untouched, and an unsafe
  path (symlink, directory, case alias) refuses with `path_blocked`.

### Changed

- New spec-review sessions now publish a schema-2 history manifest instead of
  the legacy single-round schema-1 bundle. The schema-2 manifest declares its
  ordered round history — every retained round keeps its four immutable lens
  observations, their exact file digests, and the digest of the spec bytes that
  round reviewed — and labels its dispositions
  `unverified-caller-recorded-claims`, so an agent-recorded `rejected`/`accepted`
  set or a self-authored `approved_at` can no longer pass as human approval.
  Any round repeating an earlier spec digest must be visibly labeled
  `repeats_earlier_spec`; an unlabeled declared repeat, an invented repeat
  label, an unlisted file, or a missing disposition for a retained finding
  occurrence refuses publication and decomposition, and a high or medium
  finding can no longer be deferred. Lens observations now stage as
  `round-<n>-<lens>.json`. Already-published schema-1 bundles remain readable
  as history but no longer publish or substitute for schema-2 evidence. The
  packaged `taskrail-spec-review` skill stops for human dispositions instead of
  authoring them, and the spec-review evaluation cases now compare the actual
  agent transcript with the published bundle's declared round history and
  disposition claims. These checks cannot detect undeclared external rounds or
  authenticate the person behind a recorded decision.
- Retired the hand-produced v0.5 bootstrap spec-review directory after publishing
  the current digest-bound schema-v1 review at
  `planning/reviews/spec/v0.5.0/20260826-v05-final-review-r3/`. The superseded
  bootstrap reports remain preserved in Git history and are not represented as
  Taskrail review artifacts.
- `complete` now atomically creates and returns a fresh random lower-case 32-hex
  `completion_id`, persists it on the selected completed task, and clears that
  task's prior verification tuple and completion binding. Lifecycle metadata is
  decoded as a closed persisted shape: malformed IDs, partial tuples, explicit
  null or empty optional fields, and status-incompatible combinations are
  reported invalid, while other lifecycle writers preserve existing metadata.
- `verify`, including `--create-followup`, now publishes through the repository
  mutation lock as one normal transaction: it snapshots its selected task,
  state, task ledger, and artifact destination, validates the complete
  candidate ledger before the first write, and publishes exactly its
  verification artifacts, selected task, fresh follow-up tasks, and
  re-projected `STATE.md` — no longer re-encoding every task file or leaving
  half-written artifacts behind a mid-sequence failure. Selected-task
  frontmatter fields Taskrail does not model survive verification byte for
  byte. A concurrent holder of the mutation lock refuses with `lock_held`, an
  external edit landing mid-transaction refuses with `write_conflict` while
  preserving the edited bytes, and a handled publication failure rolls the
  whole write — including transaction-created follow-up and artifact files —
  back with `partial_write` evidence. Transaction publication and rollback
  failures now name reported repository-relative paths (never the caller's
  absolute repository location), restoring the portable-error contract for
  every writer that publishes through the transaction substrate, and verify's
  byte reach on the selected task is exactly its declared fields: the note,
  the timestamp, and nothing else. A delegated verification joins its
  parent's narrowed grant: it may create follow-ups only for its selected task
  and refuses `delegated_write_refused` when the granted write set does not
  cover exactly what it would publish.
- `next`, `start`, `complete`, `block`, and `unblock` now publish through the
  repository mutation lock as one normal transaction: they snapshot their
  complete consumed and published set, validate the full candidate ledger
  before the first write, and replace only their declared task and state files
  instead of re-encoding every task file. A concurrent holder of the mutation
  lock refuses with `lock_held`, an external edit landing mid-transaction
  refuses with `write_conflict` while preserving the edited bytes, and a
  handled publication failure rolls the write back to the original bytes with
  `partial_write` evidence. Candidate validation refuses a transition that
  would introduce a validation violation the repository did not already carry,
  while pre-existing violations are preserved and reported in the result as
  before. Delegated loop children join their parent's lock narrowed to the
  selected task and the exact write set: `start`, `complete`, `block`, and
  `unblock` within that bound publish normally, while `next`, another task, a
  wider field set, or an unauthenticated join refuses with
  `delegated_write_refused` without writing.
- Layout-2 migration now defaults implementation review to one broad round. The
  `1..2` policy range and three-reviewer ceiling remain available, while the
  canonical workflow uses one focused reviewer by default and permits objective
  evidence to close repairs from its non-recursive final-diff review.
- Repository discovery now preserves distinct managed, worktree, Git-common,
  storage, and lock identities and strictly maps layout-2 committed/local paths.
- Read-only validation, spec/task loading, reports, review evidence, artifact
  guards, and rename previews now preserve logical paths in either storage mode.
- All semantic commands now refuse `recovery_pending` without a partial result or
  write while canonical retained or malformed transaction state exists.
- `taskrail validate` accepts paired task-local `loop_policy`/`loop_reason`
  metadata, treats an absent pair as implicit hold, rejects malformed pairs and
  legacy `planning/AUTONOMY.tsv`, and preserves explicit policy across task writes.
- Every `--json` command now emits the v0.5 machine envelope — `schema_version`,
  `command`, `warnings`, and one of `result`/`error` — instead of the bare report
  or writer payload, and a failure emits a registered error code instead of
  prose-only stderr. This one-time direct-result break has no legacy switch;
  `schema_version` versions the whole document contract.
- `taskrail start`, `complete`, and `block` gain `--json`, reporting the
  transition and the validation re-run alongside it. Text output is unchanged.
- `taskrail init --json` now reports the layout marker, the write inventory,
  the `planning/NOTES.md` disposition with its continuation-note choices, and —
  with `--with-skills` — every installed skill path, replacing the prose
  `changes` list. `--with-skills` installs are no longer text-only.
- `taskrail status --json` now reports `storage` with the active mode, root, and
  physical `artifacts_dir` for transient staging.
- Warnings are published only in the envelope's `warnings` array; commands no
  longer repeat them inside their result payloads. Text output still shows them
  on stderr, and they never change the exit status.
- Task operands now require the exact full persisted ID, and `taskrail validate`
  rejects broken v0.5 completion and verification metadata chains.
- `taskrail init --with-skills` now installs Agent Skills-compliant copies with
  `metadata.taskrail_version`; `--force` safely normalizes legacy markers.
- `taskrail init` and `retrofit --apply` no longer seed generic continuation
  prose in fresh `STATE.md` files; packaged workflow guidance keeps durable task
  context in task notes, blockers, verification reports, or follow-up tasks.

### Fixed

- Read-only Git probes now suppress Git's optional locks and index refreshes, so
  loop dry-runs cannot change `.git/index` merely by checking repository status.
- `taskrail local status` no longer reports a packaged skill copy the adopter
  committed as `local_exclusion_invalid`: a Git-tracked copy belongs to the
  adopter, is absent from the managed exclusion rows, and does not clear
  `promotion_ready`, while untracked copies keep the managed exclusion
  requirement. `local promote --with-skills` agrees: it leaves a tracked copy
  untouched — neither rewriting nor reporting it — and removes only the managed
  exclusions of untracked copies.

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
