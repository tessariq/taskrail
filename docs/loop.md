# Bounded Loop Execution

`taskrail loop` hands a tracked task to a command that you choose, usually an agent,
and checks what the command leaves behind.

## Quickstart

This runs one task. You need a repository
[set up with Taskrail](../README.md#1-drive-an-ai-agent-through-tracked-work-without-losing-the-plot)
and a `todo` task whose dependencies are completed. Commit everything first, and stay on
a branch: the loop refuses uncommitted changes and a detached `HEAD`.

In the commands, replace `T-001-add-a-login-page` with the full ID of your task, and
`my-agent` with the command that starts your agent.

1. Allow the task, and commit that decision. The loop runs only tasks that you allowed.

   ```sh
   taskrail task loop allow T-001-add-a-login-page --reason "small and well specified"
   git add planning
   git commit -m "chore: allow the login page task for the loop"
   ```

   With local storage, skip the commit, because Git ignores the plan.

2. Preview the run. This starts nothing.

   ```sh
   taskrail loop --dry-run
   ```

   The output must start with `action:run` and name your task. If it says
   `action:none`, `taskrail task loop list` shows why no task is eligible.

3. Run the loop.

   ```sh
   taskrail loop --timeout 30m --result-file ../loop-result.json -- my-agent
   ```

   Taskrail starts everything after `--` directly, without a shell, in the root
   directory of the repository, and **writes the prompt to its standard input**. The agent
   must start, complete, and verify the task, and **leave exactly one new commit** on
   top of the current one, with nothing uncommitted. The prompt describes the task and
   these lifecycle steps. For every Taskrail command that changes state, the agent
   **must use the program that `$TASKRAIL` names**. The loop refuses any other copy, even
   an identical `taskrail` on `PATH`. The built-in prompt says so; a
   [replacement](#replacement-prompts) must say it too.

4. Read the result.

   ```sh
   cat ../loop-result.json
   ```

   If the task passed, the loop exits with 0 and `result.last_iteration.outcome` is
   `completed_pass`: the task is completed, verified, and committed. Review the commit
   and push it yourself. `result.outcome` only says why the loop stopped. **After a single
   task it is normally `no_work`**, because no other allowed task is left, or
   `iteration_limit` if there is one.

   If the loop failed, it exits with 1 and the file has `error` instead of `result`.
   Start with `error.message`, and with `next_action` and the violations in
   `error.details`. If the agent left its task unfinished, clean up as in
   [step 3 of the recovery](#recovering-an-abruptly-killed-coordinator) before you run
   the loop again.

The loop never overwrites a result file, so choose a new name for the next run. If the
loop was killed and there is no result file, follow
[the recovery steps](#recovering-an-abruptly-killed-coordinator).

## Bounds of a run

The `loop` family runs tracked work unattended within explicit, operator-set
bounds. The `v0.5.0` specification defines it. The
[README](../README.md) covers the interactive core loop; the rest of this page holds
the loop contract.

Taskrail never launches unattended work implicitly: a task is eligible only when
an operator has explicitly allowed it, and every launch boundary — task
selection, prompt bytes, clone width, delivery target — is frozen before a child
process starts.

**`--parallel` above one and `--delivery review` are experimental in v0.5.**

## Loop policy on tasks

Tasks may carry paired `loop_policy: allow|hold` and `loop_reason: <reason>`
frontmatter. Omitting both means an implicit hold with reason
`implicit hold: loop policy is not set`; `taskrail validate` rejects incomplete
or malformed pairs. Lifecycle and task writers preserve explicit policy metadata,
and `STATE.md` does not duplicate it.

```sh
taskrail task loop list [--json]                 # effective policy for every task
taskrail task loop allow <task-id> --reason "…"  # todo/blocked tasks only
taskrail task loop hold  <task-id> --reason "…"
taskrail task loop clear <task-id>               # back to the implicit hold
```

`task loop list` reports each task's effective loop policy, held dependency
closure, and unattended eligibility without changing task files, `STATE.md`, or
ordinary lifecycle selection. The `allow`/`hold`/`clear` writers preserve all
other task bytes, reproject `STATE.md` transactionally, and refuse delegated
loop children. All accept `--dry-run` and `--json`.

## Previewing a run

```sh
taskrail loop --dry-run --json
```

Dry run publishes the highest-ranked explicitly allowed task, its frozen
implementation prompt, and the delivery/review limits — without launching a
child process. Without `--json` it prints only a one-line summary, which
does not name the tasks of a parallel run.

## Flags

| Flag | Default | Meaning |
|---|---|---|
| `--dry-run` | off | [Previews the run](#previewing-a-run). Takes no child command and no `--result-file`. |
| `--json` | off | Prints the preview as JSON. Only with `--dry-run`; a run writes its JSON to `--result-file`. |
| `--max-iterations <n>` | `1` | The most tasks that one invocation runs. **It also caps `--parallel`**, so `--parallel 3` alone still runs one task. |
| `--timeout <duration>` | none | Limits each child, check, and review adapter call separately, for example `90s` or `30m`. Without it, a child that hangs blocks the loop until you [interrupt it](#interrupting-a-loop). Review delivery requires it. |
| `--result-file <path>` | none | Writes the outcome to a [new file outside the repository](#result-file). Review delivery requires it. |
| `--check <path>` | none | Your [read-only check](#caller-owned-sequential-check) of each delivered task. Required when more than one task can run at once. |
| `--max-review-rounds <1\|2>` | `implementation_review_max_rounds` in `.taskrail/config.yml`, which is `1` unless you change it | The most implementation reviews that the prompt allows the agent. Taskrail does not count them. |
| `--allow-prompt-override-sha256 <digest>` | none | Authorizes one [replacement prompt](#replacement-prompts). Without it, a loop refuses a replacement. |
| `--parallel <n>` | `1` | Experimental above one. The most tasks that run at once, each in its [own clone](#parallel-clone-frontier). |
| `-h`, `--help` | off | Prints the flags. |

The flags below are refused unless both `--parallel` and `--max-iterations` are above one:

| Flag | Default | Meaning |
|---|---|---|
| `--workspace-root <dir>` | the temporary directory of the system | Where Taskrail creates the `taskrail-parallel-<number>` directory for its clones. It must exist outside the repository, belong to you, give no access to others (`chmod 700`), and have no symbolic link in its path. Windows refuses this flag, because Taskrail cannot check the owner there. |
| `--clone-depth <n\|full>` | `1` | How many commits of history each clone has. |
| `--keep-workspaces <never\|failure\|always>` | `failure` | Which clones stay after the run. `failure` keeps the clones of tasks that were not integrated, and the integration clone if the batch was not published. With review delivery, it also keeps the clones of all unpublished tasks. `always` keeps all. `never` removes all, so unpublished work is lost. |
| `--delivery <local\|review>` | `local` | [How the batch is published](#delivery). `review` is experimental. |
| `--review-adapter <path>` | none | The executable that publishes for `--delivery review`, which requires it. |
| `--review-protocol <name>` | none | `checked-combined-v1` is the only value. A run with `--delivery review` is refused without it. |

## Limits

- **An exported `TASKRAIL` stops the run**, even if it is empty: `loop refuses inherited
  TASKRAIL`. The preview does not notice it. Start the loop with
  `env -u TASKRAIL taskrail loop ...`, or unset the variable.
- **No directory in the path of the result file may be a symbolic link**, such as `/tmp`
  on macOS ([details](#result-file)).
- **A child that resolves a conflict in a parallel loop can drop or change a product file
  that had no conflict**, and the batch still reports `batch_pass`. Taskrail does not notice
  that, so let `--check` build and test the whole product. See [what a conflict child can
  lose](#what-a-conflict-child-can-lose).
- **A parallel loop needs committed storage and the main worktree.** It refuses local
  storage and linked worktrees.
- **Parallel clones have no tags and no other branches**, even with `--clone-depth full`,
  so `git describe` fails there.
- **Parallel clones do not have your repository's Git hooks or its `.git/config`.** A
  `pre-commit` hook, a `core.hooksPath`, or a `user.name` that you set only in this
  repository does not apply to the commits of a parallel loop. Put what the hooks verify
  into `--check`, and set your Git identity globally. Global hooks do run in the clones.
  A sequential loop works in your repository, so its hooks run there.
- **A child of a parallel loop can push to your repository**, because it is the `origin` of
  the clone. If one pushes a branch there, the batch publishes nothing and ends as
  `batch_failed` with `source_drift`. The report does not name the child, and no commit is
  lost. Tell your agents not to push. Before you run the loop again, delete the branch that
  they pushed.
- **If a child of a parallel loop blocks its task, your repository does not get the reason.**
  The task stays `todo` there, and the next loop can run it again. The reason, the failed
  verification, and new follow-up tasks are only in the clone that `workspace` names in
  `error.details.parallel.workers`. Read the task file in its `planning/tasks/`, then run
  `taskrail block` or `taskrail task loop hold` for the task in your repository, and create
  the follow-ups that you want to keep. With `--keep-workspaces never`, all of this is lost.
- **A sequential loop does not notice when a child changes your Git hooks.** A child can
  add, edit, or delete a file in `.git/hooks`, and the change also applies to later tasks
  and to your own commits. Put required checks into `--check`.
- **A loop in a Git repository without a plan reports success.** It creates an empty local
  plan, finds no task, and exits with 0 and `no_work`, for example on a branch from before
  you added Taskrail. The result file then has the warning `local_initialized`; let your
  automation look for it. The preview refuses with `not_initialized`. If a later switch to
  the branch with the plan makes commands refuse, follow the steps that they print.
- **A loop does not run in the source checkout of Taskrail itself.** If the root
  directory has both `Taskfile.yml` and `internal/toolchain/cmd/freshcheck`, run and
  preview refuse with `unsupported`.

## Git version

| Loop | Oldest Git |
|---|---|
| Sequential, including any loop with an effective width of one | 2.11 |
| The same with `--check` | 2.15 |
| Parallel, with local or review delivery | 2.29 |

**A loop refuses an older Git with `unsupported` before any task runs**, also in a dry
run. The message names the version found and the version needed. Taskrail checks the
`git` in your `PATH`, which the loop uses too. If Taskrail cannot read the version, the
loop starts.

- Parallel loops use options of `git fetch` that older versions do not know. Their tasks
  could run, but Taskrail could not publish them.
- Before 2.15, Git can rewrite its index when Taskrail only reads the status. If a check
  changes no more than the timestamp of a tracked file, as `touch` does, the loop would
  blame it for that rewrite and stop with `check_failed`. Taskrail cannot know what a
  check does, so it refuses every `--check` there. `loop --dry-run` without `--check`
  still runs, and can rewrite the index too.
- Before 2.13, a sequential loop refuses every exported `GIT_DIR` with `git_state`, even
  one that names the source repository.

## Caller-owned sequential check

Optionally supply `--check <path>` with `--parallel 1` to gate each delivered
completed pass before Taskrail selects another task:

```sh
taskrail loop --dry-run --check ./read-only-check --json
taskrail loop --check ./read-only-check --timeout 10m \
  --result-file /outside/repository/new-result.json -- child-command arg
```

Choose the executable yourself; Taskrail does not choose a tool or interpret its
output. Bare names resolve through caller `PATH`; paths containing a separator
resolve from the caller's original working directory. Missing or non-executable
checks refuse before a child launches. Dry-run resolves and hashes without
running the check. The program must stay the same during the loop: Taskrail compares its
path and SHA-256 before each run, and a difference fails the check without running it. Effective parallel widths above one require `--check`, even
when only one task is eligible. Each replayed integration commit is checked;
failure rejects and rolls back that candidate while later independent candidates
can proceed. Before each integration commit, Taskrail also runs repository
validation on the exact tree it is about to commit, including one resolved by a
conflict child. No planning file, spec, or Taskrail config change may be left
unstaged, and ignored files there count too; untracked files under
`planning/artifacts/` may stay untracked but must still pass validation. A
candidate that fails either rule is `integration_failed`. The integration commit
must then have exactly that validated tree and the author, committer, and message
of the worker's commit, apart from blank lines around the message. Your own
global Git hooks still run, and a candidate whose commit they change is
`integration_failed` too.

**A conflict child must not change the plan.** It may resolve only product, test,
and documentation files. Taskrail records how Git merged the planning files,
specs, replacement prompts, and `.taskrail/config.yml` before the child starts,
and compares what the child staged with that. If a file was added, changed,
renamed, deleted, or got another mode, the candidate is `integration_failed`, and
the reason names the file. This includes files under `planning/artifacts/` if your
repository does not ignore them. A text file that differs only in LF or CRLF line
endings counts as unchanged, because Git attributes can convert it. Edits of
`STATE.md` are never published, because Taskrail projects it again from the
integration head.

**A conflict child must not stage conflict markers of the replay.** `git add`
accepts a file that still contains them. Taskrail therefore records the marker
lines that Git wrote into the conflicted files, and looks for these lines in every
file that the resolution changes. If it finds one, the candidate is
`integration_failed`, and the reason names the file. This works for each conflict
style, marker size, and line ending. A line with the same text does not count if
the worker's commit or its parent has it in a file which that commit changes, or if
the integration head has it in a file which the replay or the resolution changes.
Documentation that already shows markers is therefore safe. The rule has these
limits:

- If one of those files already has a line such as `=======` under a heading, or
  `<<<<<<< HEAD` in a tutorial, Taskrail does not notice when the child forgets only
  that line, in any file. It does notice a forgotten `>>>>>>>` line, because Git
  names the worker's commit there.
- A child that adds a new line with the text of a marker that Git wrote is
  rejected, for example a heading with the underline `=======`.
- Taskrail does not find marker lines that the child changed, for example by
  indenting them. It also misses markers in an encoding such as UTF-16
  (`working-tree-encoding`) and in files that a Git filter such as Git LFS stores in
  another form.
- A custom merge driver can write markers that do not name the commit. If a file
  already shows exactly the same lines, they are not found.

The prompt of a conflict child names the task, its spec, the worker's commit, and
the conflicted files, and says what gets the candidate rejected. Each file name is
in double quotes on its own line, with backslash escapes, also for non-ASCII
letters. The prompt also names the worker's verification reports by a path
relative to the integration clone, such as
`../worker-02/planning/artifacts/verify/<task-id>`, because Git normally ignores
them. If the child runs in a sandbox, give it read-only access to that directory. `$TASKRAIL` is empty in
integration children, so they need `taskrail` on `PATH` for reading commands such
as `task show`; without it they can open the task and spec files directly.

**Resolutions that Git recorded with `rerere` are not used for the replay.** A Git
template can bring an `rr-cache` directory into every clone, but Taskrail turns
`rerere` off for its own replay. A conflict child therefore always starts from the
conflict as Git wrote it. Your setting still applies to workers, children, and checks.

If the replay conflicts in the plan itself, other than in `STATE.md`, or Git fails
before it can merge, Taskrail rejects the candidate without starting a child.
Workers can each create follow-up tasks without a conflict, because Taskrail gives
these tasks different numbers.

Taskrail recreates the integration clone, including its `.git` directory, from a
private copy in which no child or check runs. It does so before each candidate,
after a conflict child, before the aggregate child, and before and after the final
check. A conflict child therefore passes on only what it staged. Its unstaged
output, and any hook, replace ref, attributes file, or other state that it or a
check leaves in `.git`, never reaches a commit, a later candidate, or publication.
This includes Git LFS objects: a resolution that stages a new LFS file is
rejected unless Git LFS can download that object.
If the clone cannot be recreated, the batch stops without publication and keeps
the previous clone, with the commits accepted so far, as its workspace unless
`--keep-workspaces never` removes it.

If Taskrail cannot verify the rollback of a rejected candidate, or a conflict
child changed Git configuration, the batch stops without publication. A mutating
check stops it too, because a check must be read-only. The batch
also stops without publication when a conflict child or candidate check may have
left a process running, because that process may still be writing to the
integration clone: its processes survived termination, Taskrail could not
contain them or confirm that they ended, or its output pipes were still open
about 10 seconds after its deadline or an interrupt. The violations give the
reason, and untracked files stay in the clone as evidence unless
`--keep-workspaces never` removes it.
After the aggregate child passes, the final check must pass on the same
unchanged head before local fast-forward publication. Candidate and final
diagnostics retain the checked head and process evidence, including after
rollback.

Effective width is `min(--parallel, --max-iterations)`, not frontier size. With
`--parallel` above one, a larger `--max-iterations` is refused; see
[one frontier per invocation](#one-frontier-per-invocation).
Parallel `--delivery review` still refuses `unsupported` before workspaces,
workers, or adapter calls unless the caller explicitly supplies
`--review-protocol checked-combined-v1`. Missing-check refusal takes precedence.
So does a missing `--timeout` or `--result-file` when executing, which is
`invalid_arguments` with or without the protocol. A dry run needs no `--timeout` and
refuses `--result-file`. The opt-in also requires a cooperating schema-2 adapter.
Width-one parallel-only flag refusals are unchanged.

After a final per-child `completed_pass`, the check runs once at the repository
root, with no arguments, no shell, empty stdin, the caller environment without
added delegation credentials, and the same independent `--timeout` budget. Both
check streams go to Taskrail's stderr. Exit zero without timeout, signal,
transport/containment failure, or repository mutation passes. Taskrail compares
managed inputs, worktree content including ignored files, Git index/refs/root-ref
candidates, and repository-owned Git configuration before and after the check.
Root-ref candidates are files with uppercase names such as `MERGE_HEAD` directly in
the Git directory. A loop also compares them before and after each task. Only
`COMMIT_EDITMSG` and `MERGE_RR` do not count, because an ordinary commit writes them,
the second one if `rerere` is on.
In a sequential loop, the staged copy of Taskrail must also be unchanged.

**A passing check does not prove that the commit is complete.** The check of a
sequential loop runs in your worktree, so it also sees ignored files that the commit
does not contain. If the work needs a file that a committed `.gitignore` or one of your
own ignore rules hides, the check passes there and fails in a clone. The loop stops only
if the rule is new, see [scratch files](#scratch-files-of-a-child).

A failed check stops with `check_failed` and non-zero exit; it is never retried. The
task stays completed, so **the next loop can start tasks that depend on it**. Fix the
problem first, or hold those tasks with `taskrail task loop hold`. The same applies after
`completed_unverified` and `completed_audit_fail`.

**After `blocked_fail`, the partial work of the blocked task stays on the branch** if its
child committed product changes. The next loop can run independent tasks on top of it.
Review or revert that commit first.

**A follow-up waits for the task that it came from.** If a blocked task needs its follow-up
first, neither can start until you [turn the dependency
around](commands.md#editing-one-dependency-edge).

**The result file of a sequential loop describes only its last task.** `last_iteration`,
its check evidence, and `git.commits` leave out the earlier tasks. Their commits and task
notes remain in the repository. For complete evidence, run one task per loop.

Taskrail preserves the delivered commit, completion, and verification. It does not
undo mutations made by the check. The result file retains the pre-check Git
delivery observations, reports the repository validation after the check, and
records absolute path, executable SHA-256, nullable exit code/signal, timeout,
elapsed integer milliseconds through process drain, stream SHA-256 digests, and
ordered mutation/process violations under `last_iteration.check` (inside
`error.details` on failure). Absent or unattempted checks use null; empty streams
use the empty-byte digest. A setup/spawn failure has null exit and signal with a
process violation. Inspect this evidence and the current repository before
deciding on any recovery. Without `--check`, the sequential workflow is unchanged
apart from the nullable evidence member.

## Scratch files of a child

**A child must not hide a new file with an ignore rule that no commit contains.** Such a
file is missing from the commit, and `git status` does not show it. A sequential loop then
stops with `invalid_postflight`, a parallel worker is not integrated, and `delivery_dirty`
names the file. This covers a new rule in `.git/info/exclude` or in your global ignore
file, also one that an earlier or parallel child of the same loop added, and a new or
changed `.gitignore` that hides itself.

A child can keep scratch files in these places:

- a directory outside the repository
- a path outside the plan, the specs, and the prompts that a committed `.gitignore` ignores,
  also if the child commits the rule with its work
- such a path that one of your own rules ignored before the loop started; for a parallel
  loop, only your global ignore file counts, because clones lack the rules in
  `.git/info/exclude`
- `planning/artifacts/manual-test/<task-id>/`, for manual-test evidence of the selected task,
  if Git ignores that directory, as it does by default. With a local plan, the directory is
  `.taskrail/local/planning/artifacts/manual-test/<task-id>/`; a file in `planning/` would
  make every command refuse the project

It can also delete them before it exits. A new rule that hides no new file does not stop a
loop, and hidden files from before the loop do not count as new. The
[aggregate child](#validation-and-publication) of a parallel loop must leave no new file in
its clone, not even an ignored one.

Tools such as pytest and virtualenv put a `.gitignore` with the rule `*` into a directory
of their own. A `.gitignore` that hides itself therefore counts only if its directory has
tracked files. The loop does not notice a child that hides a whole new directory this way,
or a new file in a submodule. A parallel loop can miss a rule if one child sets another
`core.excludesFile` while the clone of another worker does not exist yet. The loop also
misses a file if the child changes a `.gitignore` from before the loop that hides itself
and adds a new rule for its directory elsewhere.

After `child_failed`, the report does not name hidden files, and the next loop takes them
for yours.

**In the artifacts directory, the loop accepts only two kinds of new files**: the reports that
`taskrail verify` writes for the selected task, and files in the manual-test directory above.
`<task-id>` is the full ID, such as `T-001-add-login`. The artifacts directory is
`planning/artifacts/`, or `.taskrail/local/planning/artifacts/` for a local plan. If you changed
`planning_dir`, `taskrail status --json` shows it as `result.storage.artifacts_dir`. The task
ends as `invalid_postflight` if its child leaves another new file there, even if Git ignores it,
or changes or deletes a file from before the child started. A symbolic link, or a file with a
second hard link, is refused too.

**A parallel loop deletes evidence together with its clones**, and
[`--keep-workspaces`](#flags) decides which clones stay. By default, the clones of integrated
tasks are deleted, with review delivery only after publication. Evidence that Git ignores does
not reach your repository. A child should not commit it, because the loop accepts such a commit
and publishes the files.

## Parallel clone frontier

`--parallel <n>` previews one ranked, dependency-ready clone frontier without
creating workspaces or launching workers; clone and delivery options are refused
when their effective width is one.

With a width above one, execution runs that frozen frontier in private
`--no-local` shallow clones, replays valid worker commits in selection order in a
separate integration clone, and fast-forwards the source branch only after
aggregate validation. `--clone-depth full` opts out of the shallow boundary, and
`--keep-workspaces` decides [which clones stay](#flags). The clones
[lack some things](#limits) that your repository has.

### One frontier per invocation

**One parallel invocation runs exactly one frontier.** It never launches a second
one, even when a published task unlocks more work. With `--parallel` above one, a
larger `--max-iterations` therefore refuses with `invalid_arguments` before any
workspace exists, in a dry run too. A smaller value narrows the batch, and the
default of `1` makes the loop sequential. Sequential loops with `--parallel 1`
accept any positive value.

After a parallel batch, `remaining_task` names the highest-ranked allowed task that
is eligible in the source repository and was not part of the frontier. A task that
the batch just unlocked can appear there. It never names a task of the batch:
those not confirmed as published are in `delivery.pending_tasks`. If it is `null`
while `validation.valid` is `true`, no other task is eligible. If
`validation.valid` is `false`, `null` can also mean that Taskrail could not tell,
and the terminal report says `not determined`.

**A new invocation selects from the source again**, so tasks of this batch that are
still `todo` there compete with the remaining one. After review delivery, that
includes the merged tasks. Bring the merge into your local branch first, or the
next loop can run them again. Only then do tasks that depend on them become
eligible.

### Exported Git variables

Parallel loops ignore exported variables that point Git at a repository, such as
`GIT_DIR`, `GIT_WORK_TREE`, and `GIT_INDEX_FILE`, which a Git hook or wrapper
script may set. Taskrail finds the source repository from its working directory,
as every command does. Its Git commands, children, checks, and review adapter
then run without `GIT_NAMESPACE`, `GIT_REFERENCE_BACKEND`, and the variables that
`git rev-parse --local-env-vars` lists, except `GIT_CONFIG_PARAMETERS` and
`GIT_CONFIG_COUNT`. Other variables, such as author identity, still apply.

Sequential loops, including any loop with an effective width of one, pass on every
variable, because their children work in the source repository itself. **They
refuse with `git_state` when an exported variable directs Git elsewhere**, before
a child starts and also in a dry run. The refusal names the variables to unset.
Taskrail compares the worktree, Git directory, common directory, index, object
directory, and ref store that Git would use in the worktree root, where every
child and check starts, with the source repository. A relative path must therefore
be valid from that root, or from the common directory in `GIT_REFERENCE_BACKEND`.

Variables that name the source itself still work, for example in a `post-commit`
hook, and so does `GIT_ALTERNATE_OBJECT_DIRECTORIES`. Use that variable instead of
`GIT_OBJECT_DIRECTORY` for objects kept outside the source. A `pre-commit` hook of
`git commit -a` or `git commit <path>` exports a temporary `GIT_INDEX_FILE`. The
loop refuses it, because the child's commit would leave the real index outdated.

### Validation and publication

**Repository validation covers Taskrail's planning files and specs, not your
product.** Two candidates can replay cleanly and still conflict in meaning, for
example when one renames a function and the other adds a caller of the old name.
Finding that depends on the `--check` you supply and on what your child command
runs as the aggregate child. If neither builds or tests the product, Taskrail
publishes the conflict.

When integration fails, the diagnostic says why with a coded violation. The
rejected task lists its own under `parallel.workers[].violations`. A failed
integration clone, aggregate pre-check, aggregate child, or final check adds
`integration_failed` to `mutation_violations`, or `git_config_changed` when the
aggregate child changed Git configuration.

Aggregate validation is read-only and binds the exact integration commit eligible
for publication. The source is rechecked after fetch before its guarded
fast-forward.

**The fast-forward keeps your untracked files**, also those that Git ignores. Worker
clones do not contain these files or the rules in `.git/info/exclude`, so a worker
can commit a file at the same path. Publication then refuses before it changes the
branch, index, or worktree: the batch ends as `batch_failed`, and `publish_failed`
names up to 20 of the files and says how many more there are. A submodule or other
repository of yours that a commit replaces with files counts too. The integration
workspace is retained unless `--keep-workspaces` is `never`. Move all of these files
away before you merge that work yourself or run the tasks again: a plain `git merge`
overwrites ignored files, and in a sparse checkout even `--no-overwrite-ignore` does
not stop it. Work that replaces a submodule must be merged by hand, because the loop
needs its submodules in place.

**Do not create files in the source while a batch publishes.** Taskrail checks just
before the fast-forward. In a sparse checkout, Git can still overwrite a file that
appears after that check. In any checkout, it can still delete a repository that you
create after it in a directory that a commit replaces with a file.

Ignored files at other paths do not affect a batch. If a published commit removes the
rule that ignored such a file, the batch still passes, but `git.clean` is `false`
because Git now shows the file. The next loop refuses until you ignore, commit, or
move it.

**A final fast-forward is not a durable all-or-none transaction.** If interruption
leaves uncertain branch, index, or worktree state, Taskrail reports what it
observed and never retries or overwrites drift. Inspect and repair that Git state
deliberately before a new loop invocation; preflight refuses a dirty worktree.

### What a conflict child can lose

When a task of a parallel loop conflicts with one that is already integrated, a child
resolves the conflict. **Taskrail does not compare the product files of the result with the
worker's commit.** The child can delete a new file, or undo a change in a file that had no
conflict. If the check passes, Taskrail publishes the result, and the batch reports
`batch_pass`. In the files, Taskrail itself rejects only changes to the plan and
[leftover conflict markers](#caller-owned-sequential-check).

- **Let `--check` build the whole product and run all of its tests.** It then fails if the
  product needs the lost work, and the task is reported as `integration_failed` and not
  published. The check cannot notice if the child also dropped the test for that work.
  Your command can look for such losses too when it runs as the
  [aggregate child](#validation-and-publication).
- **To compare the commits yourself, run the loop with `--keep-workspaces always`.** By
  default, the clones of integrated tasks are deleted. In the result file, each entry of
  `result.parallel.workers`, or of `error.details.parallel.workers` if the loop failed, has
  the `workspace` and, for an integrated task, the `integrated_commit`. After local
  delivery, run these two commands in your repository:

  ```sh
  git -C <workspace> show --binary HEAD
  git show --binary <integrated_commit>
  ```

  Both must change the same product files. `STATE.md` can differ. For a file that had no
  conflict, the file mode and the added and removed content must be identical. Delete the
  `taskrail-parallel-<number>` directory when you are done.

## Delivery

Local delivery is the default. `--delivery review --review-adapter <path>` sends
each provider-neutral JSON request directly to one caller-owned executable and
requires `--result-file <external-path>` so its terminal adapter outcome remains
durable after the foreground run. It also requires `--timeout <duration>`, which
limits each adapter call. An adapter that writes more than 1 MiB to stdout is
stopped, and the batch fails with an `adapter_failed` violation. As after a timeout,
`delivery.publication` is then `unknown` if the call could change remote state.
Taskrail does not embed credentials, provider APIs, or shell evaluation. The adapter
may wrap tools such as `gh` or `glab`, but owns their authentication and provider
semantics.

Checked review delivery first negotiates `checked_combined_ff_v1` with a read-only
capability request, before workspaces or workers. Legacy, malformed, or
unsupported responses stop there with a retained receipt; dry-run resolves the
adapter and reports the selected protocol without invoking it. The adapter must
not mutate the local checkout during any operation.

Workers and serial integration use the same local candidate checks as local
delivery. After the aggregate child and final check pass on unchanged head H,
Taskrail publishes one invocation-unique branch and opens one combined change.
Separate task commits are preserved, including an independently accepted subset
when a sibling fails. There is no per-worker remote merge or post-merge refresh.
A failing final check makes no branch, change, or merge request.

Taskrail inspects the change twice, comparing the exact target identity/ref/base,
source ref/head, passing checks, and an opaque approval/check revision token.
It revalidates the source and integration inputs, Git index/refs/worktree/config,
and check executable digest before and after adapter operations. Drift refuses
without repair, retry, or silent refresh. The one `merge_change` request requires
the adapter to enforce the same conditions at the mutation point and advance
only the expected target B to checked H. Squash, rebase, and newly generated merge
commits are unsupported. A provider that cannot guarantee this conditional
exact-head operation must not advertise the capability. Taskrail verifies
adapter-reported claims, not hosted reviewer identity or provider implementation.

The result keeps local candidate/integration/check identities separate from
adapter receipts. `delivery.publication` is `not_attempted`, `applied`, `refused`,
or `unknown`; `published_tasks` includes only confirmed exact-head application.
`pending_tasks` means not confirmed published, not known unapplied. A timeout,
lost/malformed result, or invalid identity after a mutating call is unknown even
if the remote operation actually succeeded. Preserve receipts and retained
workspaces, inspect/reconcile remote state yourself, and only then begin a new
invocation. Taskrail never retries, rolls back remote changes, or treats later
local drift/result-file failure as undoing a reported merge. Branches or changes
created before refusal can remain open; operation receipts record those effects.
Pending or refused approval stops without polling or bypassing hosted checks.

**If you write an adapter, know which repository it works in.** `repository` in the request is
also the working directory of the adapter. For `capabilities`, it is your repository. For every
other operation, it is the private integration clone, and only that one is sure to have the
commit `candidate_head`. The `origin` of this clone is your local repository, not your hosting
service, so **`git push origin` would push into your own repository**. Configure the address of
the remote in the adapter.

**Taskrail does not wait for an approval.** It inspects the change right after the adapter
opened it, and a result with pending checks or approval ends the batch. If a person has to
approve, the adapter must wait inside `open_change` or `inspect_change`, within `--timeout`.
If the batch ends first, the branch and the change stay open. Merge or close them yourself
before the next loop, because it can run the same tasks again.

Exact schema-2 request/result and receipt fields
are defined in the [machine API companion](../specs/contracts/v0.5.0-machine-api.md).

### Replacement prompts

To replace a prompt, write the complete new template to
`.taskrail/prompts/v1/<prompt-id>.md`, or to `.taskrail/local/prompts/v1/<prompt-id>.md`
with local storage. With committed storage, commit the file, because a loop refuses a
dirty worktree. Every loop uses `task-implementation`; a parallel loop also uses
`loop-integration`.

A replacement for `task-implementation` must tell the agent to run Taskrail as
`"${TASKRAIL:-taskrail}"`, with the quotes, or as `& $env:TASKRAIL` in PowerShell. In one
for `loop-integration`, use `taskrail` from `PATH`, and only for commands that read:
`$TASKRAIL` is empty there, and commands that write are refused.

A replacement requires its exact template SHA-256 through
`--allow-prompt-override-sha256`; `taskrail prompt show <prompt-id> --json` reports it
as `template_sha256`. Parallel workers check the implementation prompt against their
own clone, so set `eol=lf` in `.gitattributes` for prompt files if Git converts line
endings.

**A parallel loop cannot run with two different replacement prompts**, because the
flag authorizes only one SHA-256. If you replace both, the dry run reports
`action: invalid`, and the loop refuses with `prompt_invalid` before any task runs.
Replace only one of them, or run a sequential loop, which does not use
`loop-integration`.

**The prompts are frozen when the loop starts.** Before each later sequential
child and each parallel worker, Taskrail compares the implementation prompt found
there with the one the loop started with: built-in or replacement, its path, and
its template SHA-256. If they differ, that child does not start and
`prompt_changed` names both prompts. An invalid or unknown file among the
replacement prompts stops the child too, and `prompt_changed` then names that file.
A sequential loop then stops with `invalid_postflight`; a parallel worker fails.
Commit a replacement implementation prompt before a parallel loop, because worker
clones do not contain ignored files. Integration children always use the prompt
read from the source at the start.

One `loop-integration` prompt serves both the conflict children and the aggregate
child. A replacement can use every token that the built-in prompt uses. For the
aggregate child, whose `{{INTEGRATION_ROLE}}` is `aggregate_gate`, the values about
the task, spec, candidate, conflict, and worker evidence are empty. A replacement
with an unknown or malformed token is refused with `prompt_invalid` before a
parallel loop runs any task, also in a dry run.

### Commits with local storage

Local storage keeps the plan out of Git, so a loop there also checks the message, author,
and committer of the commit that the child leaves. If it finds one of the following, the
loop stops with `invalid_postflight`, and the `delivery_metadata_exposed` violation
quotes the text and names the line, the author, or the committer. A loop with committed
storage does not check any of this.

| Refused | Examples |
|---|---|
| The task that the loop runs, by full ID or number | `T-001-add-a-login-page`, `T-001` |
| The local plan, by its place on disk or by the logical path of one of its files | `.taskrail/local`, `planning/STATE.md`, `specs/v0.1.0.md` |
| A trailer that credits Taskrail, or whose name starts with `Taskrail-` | `Assisted-by: Taskrail`, `Taskrail-Verification: ...` |
| A statement that Taskrail made the commit | `Generated by Taskrail`, `This change was implemented by the Taskrail loop.` |
| An author or committer that names Taskrail, an agent, or the task, unless it is your Git identity | `Coding Agent <agent@example.com>`, `Claude <noreply@anthropic.com>` |

**Credit to an AI tool in the message is accepted**, such as
`Co-Authored-By: Claude <noreply@anthropic.com>`, `Generated with [Claude Code](...)`, or
`Amp-Thread-ID: ...`. The built-in prompt asks the agent to leave it out, but the loop does
not stop for it. Ordinary words are accepted too, for example `feat: add a magenta theme`,
`fix: parse the User-Agent header`, or a sentence about an agent or Taskrail.

**The Git identity from before the run is always accepted**, also in a trailer such as
`Signed-off-by`, if it matches exactly. It is the name and address that
`git var GIT_AUTHOR_IDENT` and `git var GIT_COMMITTER_IDENT` print in your repository when
the loop starts, so it includes your configuration and exported variables. An identity that
only the agent's own wrapper sets does not count.

The check reads text, not intent, and has these limits:

- It knows only common forms of credit to Taskrail. It does not notice
  `Taskrail-generated commit`, `This was written by Taskrail`, or credit inside a longer
  sentence.
- A short sentence of its own such as "Created by Taskrail." counts as credit, even if it is
  about the product. So can quoted text, code, and list items with a capital.
- A credit trailer counts if its value has `taskrail` anywhere, also in a path or address,
  as in `Verified-by: go test ./internal/taskrail`.
- It does not notice the number of the task after a hyphen, the IDs of other tasks, a
  verification ID by itself, or a logical path inside a longer path.
- In an author or committer, it knows the names of common agents and the words `agent` and
  `AI`. It also refuses a person with such a name, such as `Claude Monet`, unless that is
  your Git identity.

### Result file

Execution keeps child output streaming, so local delivery may use
`--result-file <external-path>` and review delivery requires it to receive the
one terminal schema-1 envelope. The target must be absent in an existing,
non-symlinked directory outside the worktree and Git metadata; Taskrail rechecks
that directory and creates the file without replacement after postflight.
A refused argument, such as an empty `--check`, is published there too, and so is
a flag that cannot be parsed, such as an unknown flag or `--timeout abc`, wherever
`--result-file` stands before the `--` separator. A dry run never writes the file.
An argument that another flag takes as its value does not count as a flag, so
`--timeout --dry-run` is not a dry run.

For a flag that cannot be parsed, Taskrail only prints the error when it cannot
tell whether this is a dry run or where the file should go:

- `--dry-run` has a malformed value.
- The last `--result-file` has no value, or another flag took the only one as its
  value, as in `--timeout --result-file out.json`.
- A flag took the `--` separator as its value, as in `--timeout -- agent`, and
  the arguments after it would change the destination or make this a dry run.

An unset shell variable can cause the last two; write `--timeout="$LIMIT"`
instead of `--timeout $LIMIT`.

Taskrail decides "outside" by which directory the path reaches: a different
letter case on a case-insensitive filesystem or a bind mount of a repository
directory is still refused with `path_blocked`. The check cannot see a bind
mount of a directory below one it may not read, or a filesystem such as
overlayfs that presents a repository directory as a different one. A path
through a symbolic link is refused too, and the message names the link. On
macOS, `/tmp` is such a link, so use `/private/tmp`; `/var` is accepted.

The check also runs when Taskrail cannot load the repository, for example
because of an unsupported `layout_version` or a malformed config. It then
covers the worktree, its Git directories, and the directory that holds
`.taskrail/config.yml`; managed directories can only be configured inside that
directory. If `.taskrail` or a managed directory has been replaced by a
symbolic link, loading fails and the check does not cover the link's target. An
outside destination still receives the original error. Taskrail refuses every
destination with `path_blocked` when it cannot tell where the repository, its
worktree, or its Git directory is, for example because `.git` names a missing
directory or the loop started inside a bare repository.

When it ends, `loop` prints the same diagnostic for people on stdout, with or
without a result file: the outcome, repository validation, Git state, the last
task or every task of the batch, violations, retained workspaces, and the next
action. It names each unpublished task with the reasons it has, and warns when a
child, check, or review adapter may have left a process running. A refusal
before the loop starts prints only its error. Unprintable characters, including
line breaks, appear escaped, as in `\x1b`. If the result file cannot be
published, this text still appears and the error stays
`result_file_publish_failed`. The text is not a stable format; scripts should
read the result file.

In the result file, `validation` describes only the repository. A loop can stop
with `invalid_postflight` while `validation.valid` is `true`; look for the reasons
in `mutation_violations` and `process_violations`, and follow `next_action`.

Every failed loop names a reason: a violation, a nonzero exit code, a signal, or a
timeout, in the report itself or in one of its workers or checks. These cases need
explanation:

- `task_not_passed` means that the child exited successfully but did not complete
  and verify its task, for example because it blocked the task.
- `git` describes the source as the loop last saw it, also after a batch that
  published nothing. A sequential loop records it before `--check` runs, so it does
  not show what the check changed. The loop reads it again only if it then cannot
  select or prepare the next task. `source_drift` says that the source changed during
  the batch.
- `delivery_dirty` says that the child left changes that its commit does not contain.
  Usually `git status` shows them. If the message names edited files, `skip-worktree` or
  `assume-unchanged` hides the changes from `git status`, and `git.clean` can be `true`.
  In the root directory of the repository, or of the retained workspace of a parallel
  worker, run
  `git update-index --no-skip-worktree -- <file>` and then
  `git update-index --no-assume-unchanged -- <file>`, and commit or restore the file.
  In your own worktree, do this before the next loop, which otherwise takes the edit
  for yours.
  Sparse checkouts, flags of your own, and local edits that you hide this way do not
  stop a loop. A sequential loop stops if such a file has other content after the child,
  whoever changed it. If the message says that the child replaced local edits, your
  earlier edit is gone from the file, and Taskrail has no copy of it.
  If the message names new files, an ignore rule hides them. `git check-ignore -v <file>`
  shows the rule. Remove it, then commit or delete the files, also before the next loop,
  which otherwise takes the rule for yours. If they are personal settings that your agent
  wrote with a rule in your global ignore file, you can keep both and start the loop again.
  See [scratch files](#scratch-files-of-a-child).
- `delivery_metadata_exposed` says that a loop with local storage left the plan in Git, or
  that its commit
  [names the plan, Taskrail, or an invented identity](#commits-with-local-storage). In the
  second case, the message quotes the text and says where it is.
- `postflight_evidence_missing` says that part of the repository could not be read at
  some point. If the last look at Git state failed, `git.clean` is `false` and means
  "not confirmed"; otherwise it says what the loop saw. If `git.descendant` is `false`
  too and both heads are equal, `git.head_after` only repeats the last known commit.
- `executable_changed` says that the copy of Taskrail that the loop staged for its
  children as `$TASKRAIL`, or the link that guards it, was replaced, edited, or
  deleted, or could not be read. The loop stops, even after its last task: with
  `invalid_postflight` after a sequential child, and with `check_failed` after a
  sequential check, whose evidence then holds the violation. A check that an interrupt
  stopped still ends as `child_failed`. A parallel batch looks at its own copy only at
  the end, so what it published stays and `batch_pass` becomes `batch_partial`. Do not
  run the changed file; the loop leaves what remains of it for you to inspect.
- `worker_cleanup_failed` says that a parallel worker's private copy changed, or that
  the worker could not remove that copy or release the lock of its clone. Its task is
  not integrated.
- `lock_release_failed` says that the loop could not release its mutation lock, or
  found the lock record missing, damaged, or replaced. `next_action` says what it found
  and what to do. If the lock is still this loop's, fix the cause that the violation
  names, then run the `lock clear` command from `next_action`. If the record cannot be
  read, `lock clear` refuses it, and `next_action` names the file to remove by hand.
- `lock_delegation_failed` says that the loop could not update its lock record for the
  next child, which therefore did not start.
- `executable_cleanup_failed` says that the unchanged staged copy or its guard link
  could not be removed.
- `recovery_pending` keeps the outcome and advice that the loop had before it found
  the pending recovery.

If final publication fails after review operations, Taskrail keeps the nonzero
`result_file_publish_failed` error and writes the terminal JSON document to stderr
between `TASKRAIL_LOOP_RESULT_RECOVERY_BEGIN` and
`TASKRAIL_LOOP_RESULT_RECOVERY_END` lines. This is a recovery copy, not a published
result file; the occupied destination is never overwritten. Capture stderr to
retain these observations. If stderr also fails, Taskrail reports that failure
but cannot guarantee a retained copy. Late repository recovery fences preserve
parallel receipts inside an `invalid_postflight` diagnostic rather than claiming
success or undoing external effects.

## When the output is closed

If the reader of stdout or stderr goes away, as in `taskrail loop ... | head -1`, the
loop notices only when something is next written to that stream. Checks and review
adapters write only to stderr, and the final report goes only to stdout.

- Output of a child or check that cannot be written fails that step. A sequential
  loop stops, usually with `child_failed` or `check_failed`, and exits non-zero.
- In a parallel loop, a worker or the check of one candidate fails alone, so the batch
  can still publish other tasks. If the aggregate child, the final check, or the
  review adapter cannot write, the batch fails.
- If only the final report cannot be written, the loop has already finished. With
  `--result-file`, the file holds the outcome and decides the exit code. Without it,
  the loop exits non-zero, because its report is lost.

In each case the loop releases its lock and writes the result file, if you asked for
one. A full disk behind a redirected stream has the same effect.

## Interrupting a loop

Press Ctrl-C once, or send the coordinator `SIGINT` or `SIGTERM`. It ends the
running child, check, or review adapter, starts nothing new, finishes any
rollback, and then reports. Later signals do not make it stop sooner.

On Linux and macOS, closing the terminal or losing the SSH connection sends `SIGHUP`
and does the same. Nobody sees the final report then, so use `--result-file` to keep
the outcome. To let a loop outlive its terminal, start it with `nohup` and send its
output outside the repository. Otherwise `nohup` may create `nohup.out` in the
worktree, and the loop refuses to start in a worktree that is not clean:

```bash
nohup taskrail loop --result-file ../result.json -- <command> >../loop.log 2>&1 &
```

On Windows, closing the console also interrupts the loop, but Windows ends the process
a few seconds later. If cleanup takes longer, the lock can stay held and the result
file can be missing.

A loop that stops early usually ends as `child_failed`, and an `interrupted` entry
in `process_violations` names the signal and the step it stopped. These cases
differ:

- `invalid_postflight` takes precedence when an interrupted sequential child left
  the repository in a state that breaks the loop's rules or changed the staged copy of
  Taskrail, when the next task cannot be selected or prepared, or when a recovery is
  pending.
- A parallel batch does not report an interrupt that arrives while it validates the
  repository and cleans up its workspaces at the end.
- A sequential loop whose child or check had already failed by itself keeps that
  outcome, and the entry can be missing.
- An interrupt that arrives once publication has begun does not undo it. If
  publication completes, the batch keeps its outcome and names no interrupt.
- A child or check that had already failed by itself when the interrupt ended the
  wait for its output keeps its own exit code.
- If a service stop or a closed terminal signals every process of the job, a child or
  check may exit before the loop acts on the signal. It then counts as interrupted
  only if the signal ended it or it exited with 129, 130, or 143, the usual codes for
  `SIGHUP`, `SIGINT`, and `SIGTERM`. Any other nonzero code counts as its own failure.

What the interrupt leaves behind:

- A task that already passed keeps `completed_pass`. In a sequential loop it is
  delivered, even if its check did not run or finish.
- With local delivery, a parallel batch publishes nothing unless its fast-forward
  had already started. If that stopped halfway, `publish_interrupted` says to
  inspect the source before any retry.
- With review delivery, a branch or change that the adapter already created stays.
  An operation that was changing something when it was interrupted has an unknown
  effect. The result file keeps the receipts.
- Workspaces follow `--keep-workspaces`, as after any other failure.

An interrupt during preflight is a refusal that names it. A child or check that
reaches its `--timeout` keeps its own outcome.

## What happens when the coordinator is killed

A coordinator killed with `SIGKILL` cannot drain its child or run postflight.
Two separate protections apply, and only the first covers every descendant.

**Delegated writes stop.** Once the coordinator is provably dead, a delegated
writer started on the same host refuses with `delegated_write_refused` before
changing anything, whichever descendant runs it. On Linux and macOS the proof is
a kernel file lock that the coordinator holds on its lock record while it lives,
so a reused or hidden PID does not matter. Windows checks the recorded PID. An
owner on another host, or one whose liveness cannot be established, is not
treated as dead. These limits remain:

- A writer that joined the lock before the coordinator died may still finish.
- On Windows, a reused PID can make a dead coordinator look alive. The join is
  then allowed.
- On a filesystem without `flock`, liveness is unknown and the join is allowed.
  If the filesystem supports `flock` but cannot grant it, or makes the held
  record unreadable as some Linux SMB mounts do, the loop refuses to launch a
  child.
- A sandbox that shares the hostname but not the kernel's file locks, such as a
  virtual machine, can make a live coordinator look dead. Its delegated writes
  then refuse.

**Other writers refuse too.** A process that carries the loop's delegated
environment cannot run a writer that takes the lock itself, such as
`import --apply`, `init`, or `local promote`. That stays true after an operator
clears the dead coordinator's lock
([details](commands.md#inspecting-and-clearing-stale-locks)). The check trusts the
environment: a child that unsets the `TASKRAIL_*` variables looks like a direct
operator, and Taskrail does not detect it.

**Processes may keep running.** Refusing delegated writes does not stop an orphan
from editing files, committing, or calling external services.

| Platform | When the coordinator is killed |
|---|---|
| Linux, macOS | A small `/bin/sh` watcher outside the child's process group kills that whole group. |
| Windows | Closing the kill-on-close job ends the child and every descendant still in the job. |

This is best effort, not a guarantee that every descendant dies:

- On Linux and macOS, a descendant that calls `setsid` or otherwise leaves the
  process group keeps running. A live coordinator's timeout or interrupt cleanup
  does not reach it either. If the child's pipes are still open about 10 seconds
  after the `--timeout` deadline or interrupt, the coordinator closes its ends
  and returns; output it has not read by then is lost. Cleanup that has to force
  termination can take longer. Without `--timeout` or an interrupt, the
  coordinator waits until the descendant releases the pipes.
- Linux and macOS have no kernel-enforced equivalent of the Windows job here. If
  the watcher is killed too, or the coordinator dies before the watcher starts,
  the group keeps running.
- The watcher cannot kill processes that run as another user.
- On Linux, cleanup by a live coordinator reads `/proc` to tell exited processes
  that nobody has reaped from running ones. If it cannot get a complete view, for
  example because `/proc` is missing, mounted with `hidepid`, or belongs to
  another PID namespace, unreaped processes still count as survivors and the
  child fails.
- If `/bin/sh` cannot start, the loop stops the child and reports it as failed.
- Privileged or permitted breakaway processes can leave a Windows job.

The same process handling applies to `--check` executables and review adapters,
which never receive delegation credentials. Review adapters and parallel
integration children get the delegation variables with empty values, so they
count as delegated and Taskrail writers refuse there.

## Recovering an abruptly killed coordinator

Each invocation stages its executable under the canonical Git common directory's
`taskrail/executables/` directory. The filename is the binary's SHA-256 plus a
random staging ID (and the executable suffix on Windows). A matching
`.owner-<random-id>` hard link guards its file identity. Normal cleanup validates
the digest and both identities before removing only that invocation's pair.
If any of these checks fails, it removes neither file but still tries to release the
loop's lock.
Abrupt termination can leave either or both entries; later invocations use fresh
paths and do not reuse, overwrite, or automatically delete these leftovers.

1. Stop new writers and loop launches across **all linked worktrees** for the
   duration of recovery. Establish that the old coordinator and its descendants
   have exited; [orphans can outlive it](#what-happens-when-the-coordinator-is-killed),
   and clearing the lock does not terminate them. An orphan without delegation
   variables, because it unset them or descends from a `--check` executable, can
   then run any Taskrail writer. On Linux and macOS, `ps -ef` lists what still runs.
2. Run `taskrail lock status` to inspect the recorded PID, host, and delegated
   executable digest when present. For the lock of a killed loop it ends with the
   `taskrail lock clear <lock-id> --expect-sha256 <digest>` command; run exactly that.
   A changed lock refuses, and so does a PID that is in use on this host while nothing
   proves that the coordinator is gone; do not bypass that refusal. If you know that it
   is gone, `lock status` names [a manual step](commands.md#the-next-step-that-lock-status-prints).
   [Transaction recovery](commands.md#recovering-retained-transactions) takes
   precedence if a recovery fence exists.
3. Look at the task with `git status`, `git log`, and `taskrail status`. A new loop
   refuses uncommitted changes and any `in_progress` task. With local storage, Git ignores
   the task files and `STATE.md`, so commit only your product files.
   - If the task is still `in_progress`, run
     `taskrail task release <task-id> --reason "the loop was killed"`. Keep or delete the
     unfinished changes, then commit what is left together with the task file and
     `STATE.md`.
   - If the task is completed but not verified, run its checks and `taskrail verify`
     yourself, then commit.
   - If the task is verified, commit what is not committed yet. The loop did not get to
     inspect this task, so review the commit and run your `--check` by hand.
4. After a parallel loop, look for its `taskrail-parallel-<number>` directory in the
   [workspace root](#flags). A killed loop leaves it behind even with
   `--keep-workspaces never`. In a clone there, `git remote get-url origin` names the
   repository that it belongs to. The tasks in your repository are unchanged unless
   [publication had begun](#validation-and-publication), so you can run them again. Save
   any work that you want from the clones, then delete the directory.

   **After review delivery, first look for a branch or change that the adapter created.**
   If it was merged, bring the merge into your local branch before you run the loop
   again. Otherwise the loop repeats those tasks.
5. Preview and run the loop again. The killed loop wrote no result file, unless it
   had already finished. The new run works even if the abandoned
   executable files remain; removing them is optional.
6. To reclaim disk space, keep the repository quiescent as in step 1. Find the
   common directory with `git rev-parse --git-common-dir`, whose output can be relative
   to the current directory, then inspect its `taskrail/executables/` entries without
   following symlinks. Select only exact abandoned paths, never a wildcard or
   the whole directory. Check that the files are regular, their SHA-256 matches
   the filename's digest, and any owner link has the same file identity. Legacy
   versions used the digest alone as filename. Recheck identities and bytes
   immediately before removing only those inspected entries and their matching
   owner links with OS file tools. Refuse unexpected paths, links, changed bytes,
   uncertain ownership, or an inability to exclude concurrent launches; leave
   them for investigation. On Windows, also wait for executable handles to close.

`lock clear` removes only the lock record, never executable files or transaction
data. It is not a staged-file garbage collector. Taskrail does not infer that a
staged file is abandoned from its age or from lock absence.

## The `taskrail-loop` skill

Use the packaged `taskrail-loop` skill when an operator needs one interactive,
provider-neutral loop run. It elicits unresolved caller-owned choices, explains
the structured dry-run and requires confirmation, then supervises the one
coordinator invocation through its external result file. The skill reports
worker, integration, delivery, and optional caller-owned CI evidence, but never
selects work, mutates Git or planning state, or substitutes for Taskrail's
coordinator or review adapter.
