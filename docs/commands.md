# Taskrail Command Reference

Deep-dive reference for command behaviors that need more than a flag list. The
[README](../README.md) covers the core loop (`validate → next → start → complete
→ verify`) and installation; this page holds the contracts and edge cases behind
the individual commands.

Commands act on the repository that holds the physical working directory, as Git
does, and report its physical path when the shell entered it through a symlink.
The same holds for a folder entered in another letter case, through a Windows
junction, or by a short name. Inside the repository, managed files must be reached
by their own names and without links.

## Command effects

Taskrail commands intentionally use different write conventions based on risk:

| Class | Current examples | Effect |
|---|---|---|
| Read-only | `validate`, `status`, `stats`, `coverage`, `task show`, `spec list/show/diff`, `prompt list/show/render`, `task loop list`, `loop --dry-run`, `review show`, `lock status`, `local path/status`, `version`, `completion` | Inspect only; never rewrite tracked planning state. |
| Mode-dependent initialization | `init` | Fresh, unmarked-standard, and current-layout adoption/repair paths may write immediately; detected migration or retrofit paths preview unless `--apply` is supplied. Fresh/adopted writes, including `--with-skills`, publish as one locked normal transaction. Without a marker, the files decide what `init` does, see [unmarked repositories](#init-without-a-marker). `--with-skills --force` backs up an edited skill as `<file>.bak.<time>` before replacing it: beside the skill in committed storage, and under `skill-backups/` in the ignored local artifacts directory (`.taskrail/local/planning/artifacts/` by default) in local storage. Layout-creating outcomes also append a marked `.gitignore` block that keeps `planning/artifacts/` output out of Git status, preserving existing user rules; marker-only adoption writes nothing else. With `--with-skills`, it refuses to write [skills behind a link](migration.md#skills-behind-a-link). `init` refuses before any write if the result would lack files of its layout or have a `STATE.md` of another one. A repository at layout 1 reports the read-only layout 2 upgrade preview instead — that upgrade publishes the same `.gitignore` candidate inside its one durable migration transaction (see [migration.md](migration.md)). |
| Preview by default | `retrofit`, `repair` | Report a candidate; `--apply` is the write opt-in. Retrofit apply publishes its complete scaffold under the repository lock, while its preview rechecks inputs without creating lock or transaction artifacts. |
| Local semantic promotion | `local promote` | Previews ignored local specs, planning, prompts, exclusions, and installed-skill preservation with zero writes. `--apply` atomically publishes semantic bytes into committed paths, removes only their exact local sources and local-mode exclusions, and never creates a Git commit. In the same transaction it appends the marked `.gitignore` block that `init` writes, unless a rule there, or a line in an existing block, already names the artifacts directory; existing content, including uncommitted changes, stays. If that needs a write to a `.gitignore` that is a symbolic or hard link or not a regular file, preview and apply refuse. `--with-skills` separately makes only validated, unchanged managed skills visible by removing their exact exclusions. Skill backups made in local storage stay there, ignored. A [link on the way to the skills](migration.md#skills-behind-a-link) stops it, also without `--with-skills`. [Files of another worktree](#when-another-worktree-stops-a-promotion) can stop it. |
| Apply with preview option | `task rename`, `task repoint`, `task release`, `task author`, `task dependency add/remove`, `task loop allow/hold/clear` | Write by default; `--dry-run` validates the candidate first. |
| Lifecycle/state writers | `next`, `start`, `complete`, `block`, `unblock`, `task release`, `verify`, `spec activate`, `task new` | Rewrite `STATE.md` and sometimes task files; inspect `git status` afterward. |
| Spec scaffold | `spec add <version>` | Creates `specs/<version>.md` and adds it to the reading order in `specs/README.md`. It does not change `STATE.md` or the active spec. |
| Loop execution | `loop -- <command>` | Holds the repository lock while your command runs. In a sequential loop, that command changes and commits the task files, `STATE.md`, and your product in your worktree. A parallel loop works in private clones; with local delivery it then fast-forwards your branch, and with review delivery your adapter publishes. See [bounded loop execution](loop.md). |
| Operator lock recovery | `lock clear <lock-id> --expect-sha256 <digest>` | Removes only the unchanged mutation lock observed via `lock status`; refuses while the owner may still run on this host and never touches retained transaction data. Never rewrites tracked planning state. |
| Operator transaction recovery | `recover <transaction-id> [--take-over-lock <lock-id> --expect-sha256 <digest>] [--apply]` | Previews the single safe action a retained durable transaction derives (restore-original, accept-candidate, clear-fence); `--apply` performs exactly that action. A held lock requires the paired, exact observed takeover operands; an owner that may still run on this host still refuses. |
| Reviewed import writer | `import --apply <draft>` | Validates an external draft and writes its bounded task/spec/state set. Without `--apply`, every `import` form only previews and writes nothing. |
| Review publisher | `review publish --type task\|spec\|decomposition\|workflow` | Validates an ignored proposal and exact reviewed subjects; `--dry-run` is read-only. Workflow apply durably publishes its report and `INDEX.json` as one recoverable pair; other types create one absent review session directory. Neither changes task lifecycle or planning state. |

`next` is not a read-only selection probe: it persists `next_action` and
`updated_at`. Use `status` when you need the same next-task computation without a
tracked write.

With no active task, the `STATE.md` status reads `blocked` only while a blocker
belongs to a task on the active spec, and then `next_action` names that blocker.
Blocked tasks that point at another spec stay listed under `## Blockers` but
leave the status `idle`. `complete`, `block`, `unblock`, and `task release`
recompute this when they leave no task active. `spec activate` and `task
repoint` recompute it too, because each changes which blockers count, and
`repair --apply` restores it in a `STATE.md` an older binary wrote. Those three
replace `next_action` only when it points at a blocker or the state becomes
blocked, so a pointer `next` or `verify` wrote is kept. `next` never changes the
status.

`next`, `start`, `complete`, `block`, `unblock`, `task release`, and `verify` take
the repository mutation lock and publish their exact state/task write set (plus
verification artifacts and any `--create-followup` task) transactionally. So do the
task mutation writers — `task new`, `task rename`, `task repoint`, `task author`,
and `task dependency add/remove`: rename publishes its coupled move by filesystem
operations (no `git mv` staging), and each writer publishes only the task and state
files it declares. A concurrent writer refuses with `lock_held`; unselected task
bytes are never re-encoded.

Notes and reasons may contain any Markdown, except the path of a file under
`planning/artifacts/`. This covers `complete --note`, `block --reason`,
`unblock --reason`, and the `--details` or `--followup-description` of a created
follow-up task. Text of one line stays on the line of its entry. Text of more
lines, whether they end with LF, CR, or CRLF, is written below that line as a
quote (`  > `), so Taskrail never reads a heading, a code fence, or a copied
verification line in it as its own. Other control characters are kept as they are.
`task release --reason` takes one line without control characters. In a task
file, a note or reason of one line that alone would read as a verification record
is quoted too.

Text that an older version wrote into a task file is not changed, so a heading or
an open code fence in it can still affect that task
([close an open fence](#applying-a-reviewed-task-body)). An older `STATE.md` with a
block reason of more than one line, or with `## Notes` in a reason or title, gets
its new form from the next command that writes `STATE.md`. Until then `repair`
reports the difference, and `repair --apply` fixes it.

Each successful `complete` also creates a fresh random lower-case 32-hex
`completion_id`, persists it on the completed task, and returns that exact value.
Completing again replaces the identity, and completion clears prior task-level
verification metadata without changing repository-level verification history.
If the last repository verification was for this task before completion,
validation checks it against the latest unbound verification in Implementation
Notes and any available reports.
A missing report never makes a repository invalid, whether it is a clone, a
cleaned checkout, or the source of a parallel loop. For each task whose
verification is checked, every report present must be readable, and every report
with a verification ID must name that task. The latest report must agree with
the task, and the predecessors must not form a cycle. While completion has
cleared the last repository verification from its task, every noted report of
that task must agree with its note. An unrelated report, such as one left by
another branch, has no further effect. Even an earlier pass leaves the new
completion unverified.

## What `verify` records

`verify` runs no checks and does not judge the result. It records what the caller
attests with `--result`, `--summary`, and the optional `--details`. The task's
`## Verification Notes` section names the checks that a verifier must run first.
`verify` does not read that section or ask whether the checks ran. If you record a pass for
a task that is not completed, `verify` warns and records it anyway. That pass does not count
for a later completion, so run `complete` first.

In committed storage, a verification has two parts. `verify` writes both, but does
not create a Git commit:

- **For you to commit:** the task file gets the result, the time, the verification
  ID, and the previous verification ID, if any. A pass of a completed task also
  records its completion ID. These go into the frontmatter and into one line under
  `## Implementation Notes`. `STATE.md` shows the latest verification of the
  repository. Neither file gets the summary or the details.
- **Local only:** `plan.md`, `report.json`, and `report.md` in
  `planning/artifacts/verify/<task-id>/<timestamp>-<verification-id>/` hold the
  summary and the details. With the `.gitignore` rule that `init` writes, Git
  ignores the directory, so a clone does not have them, and `validate` accepts that.

`--create-followup` also creates a task file for you to commit. Without
`--followup-title` its title contains the summary and its ID can contain words of
it, which `STATE.md` can then name as the next action. Without
`--followup-description` its description is the details, if you gave any.

Each run adds a record with a new verification ID. Running `verify` again does not
restore a lost report. In local storage, the task files and `STATE.md` stay local too.

## New repositories

Read-only commands and previews that need a plan, `task dependency add/remove`,
`local promote`, and `review publish` never initialize a repository. In one without
Taskrail they fail with `not_initialized`, write nothing, and name `taskrail init` and
`taskrail init --local`; `validate` names both in its report. These need no initialized
repository: `init`, `retrofit`, `import` previews of an unreviewed source,
`prompt list/show`, `lock status/clear`, and `recover`.

If the project already has files in `specs/` or `planning/`, the message says so.
`taskrail init` then only previews what it would add, as it does for a `notes/`
directory with files, and `--apply` writes it. `taskrail init --local` works only while `specs/` and
`planning/` hold no files. If Git would ignore the marker, or a local plan would hide files
of another worktree, the message says which command does not work yet. Beside an
[entry of an earlier local plan](#an-entry-of-an-earlier-local-plan), other rules apply.

A repository that lost files is not new. It counts as damaged if `.taskrail/`,
`planning/STATE.md`, `planning/tasks/`, or `planning/reviews/` is on disk, in the Git
index, or in the current commit. If both the marker and `STATE.md` are gone, these
commands do not advise `init`, and most report the missing file. Restore the files;
running `init` there could hide your work.

### Init without a marker

`taskrail init` writes `.taskrail/config.yml` last. Without that marker, the files in
`specs/`, `planning/`, and `notes/` decide:

| Files | What `init` does |
|---|---|
| None, or a `planning/` directory and only unchanged starter files of a first `init` that failed or was killed | Keeps them and creates the rest |
| A `STATE.md` of layout 1, or one with recorded work, its active spec, and `specs/README.md` | Adopts the plan: writes only a marker, with the layout that `STATE.md` has |
| Files of the project, but no plan | Previews what it would add |
| Tasks without `STATE.md`, a `STATE.md` that is not Taskrail's, or a plan without its active spec or `specs/README.md` | Refuses, writes nothing, and names the reason |

An adopted plan gets the default settings. If the plan had others, such as a custom
`specs_dir` or `planning_dir`, restore the marker from Git before you run `init`: it does
not look for a plan in other directories.

After a kill, the next `init` first refuses because of the lock. Follow
[`lock status`](#inspecting-and-clearing-stale-locks), then run `init` again.

### Worktrees and repositories inside another one

Inside a Git worktree, a command uses only a plan at its root, never one of an outer
directory. This applies to a linked worktree in, for example, `.claude/worktrees/x`, to a
submodule, and to any other repository inside a managed one. Without a plan there, commands
behave as in a new repository. If the outer directory has a `.taskrail/config.yml`, the
message to run `init` also names both directories. To use the outer plan, run the command in
the outer worktree.

Commands that initialize local storage implicitly, such as `next`, start a separate plan
there. Their `local_initialized` warning then names both directories too. If you did not want
the new plan, delete `.taskrail` in the inner worktree, never in the one with the outer plan:
Git cannot restore a local plan. The
[entry in the exclude file](#an-entry-of-an-earlier-local-plan) stays. A linked worktree
shares that file and the lock with its repository; a submodule or a separate repository has
its own.

### When Git ignores the marker

A committed plan needs `.taskrail/config.yml` in the commit. If Git ignores that file, a
commit lacks it, and only a clone shows that the plan is broken. `init` in committed
storage, `retrofit`, and the layout 2 upgrade therefore refuse with `path_blocked`, also as
a preview, and write nothing. The message names the rule and its file:

- If `.taskrail/config.yml` exists, run `git add -f .taskrail/config.yml` in the root of the
  worktree. Git keeps a tracked file, whatever its rules say.
- If the rule is in `.git/info/exclude`, it is usually the
  [entry of a local plan](#an-entry-of-an-earlier-local-plan), which all linked worktrees
  share. Remove the block only if no worktree has ignored files of a local plan in
  `.taskrail`, `.agents/skills`, or `.claude/skills`. Skills can remain after a plan was
  deleted. Otherwise use a separate clone for the committed plan.
- Remove or narrow a rule in a `.gitignore` or in your global ignore file.

Git can also start to ignore the marker of an existing plan, for example when you undo the
commit of the plan and commit again beside a local plan in another worktree. `validate` then
fails with `repository_invalid` until you run the `git add -f` that it names. `task loop
list` exits 1 with the same finding, and `loop` refuses to start until you also commit the
file. Apart from those above, other commands still work, and every `validation` in their
results has the finding. Only the preview of `local promote` in local storage cannot foresee
it; the result of `--apply` has it.

Where Git cannot answer, for example because it is not installed, no command checks this.

**Use Git 2.25.2 or later for a local plan.** An older Git reports a file as ignored even
if a later rule, such as `!.taskrail/config.yml`, shows it again. `init --local` then
accepts the plan, and `git add -A` would stage its marker.

### When Git ignores other files of the plan

**`init`, `retrofit`, and the layout 2 upgrade check only the marker.** If a rule covers
`planning/` or `specs/`, they still report success. `git add -A` then leaves those files
out, and `validate` passes here but fails in every clone. `local promote --apply` does not
refuse even for the marker, and only prints `validation: invalid`. Before you commit a new
or promoted plan, run this in the root of the worktree:

```sh
git check-ignore .taskrail/config.yml planning/STATE.md planning/NOTES.md \
  planning/tasks/T-001-example.md specs/README.md specs/v0.1.0.md
```

Replace `specs/v0.1.0.md` with your active spec. The task file need not exist. **If the
command prints nothing, Git ignores none of them.** For each path that it prints,
`git check-ignore -v <path>` names the rule and its file. Remove or narrow that rule, run
the command again, and then commit. If you installed skills and want them in the commit,
also check `.agents/skills/autonomous-task/SKILL.md` and
`.claude/skills/autonomous-task/SKILL.md`. Use your own directories if
`.taskrail/config.yml` names others. `planning/artifacts/` is ignored on purpose.

### `git clean` deletes a local plan

**`git clean -fdx` and `git clean -fdX` delete a local plan.** Git never had those files, so
it cannot restore them. The command also deletes the skills that
`init --local --with-skills` installed, and Taskrail cannot install them again into a plan
that already exists. `git clean -fd` keeps the plan and the skills.

To delete other ignored files but keep both, exclude them:

```sh
git clean -fdx -e .taskrail -e .agents/skills -e .claude/skills
```

With `-X` instead of `-x`, `-e` does not protect them. Without `-d`, both options keep them.
Add `-n` to see what a command would delete. To protect a plan for good, copy `.taskrail/`
to a place outside the repository, or promote the plan with `taskrail local promote --apply`
and commit it.

### `git worktree remove` deletes a local plan

**`git worktree remove` deletes a linked worktree together with its local plan**, without
`--force` and without a warning, because Git does not count ignored files as changes. Git
cannot restore the plan. Before you remove a worktree, do one of these in it:

- To keep the plan in the project, run `taskrail local promote --apply` and commit it.
- To keep a copy, copy `.taskrail/` to a place outside the worktree.

To protect a worktree that you still use, run `git worktree lock <path>`. Git then refuses to
remove it until you unlock it or use `--force` twice.

### Restoring a copy of a local plan

**Do not copy a saved `.taskrail/` whole into another clone.** Only the exclude file of the
old repository hides the plan. In the new clone, commands work without a warning, but
`git add -A` stages the whole plan. Do this instead:

1. In the new clone, run `taskrail init --local`. It makes Git ignore the plan.
2. Replace `.taskrail/local/specs` and `.taskrail/local/planning` with the directories from
   your copy. If the copy has `.taskrail/local/prompts`, copy that one too.
3. Run `taskrail validate`. `git status` must not show `.taskrail/`.

In the repository that the copy came from, you can put `.taskrail/` back whole, as long as the
[entry in the exclude file](#an-entry-of-an-earlier-local-plan) is still there.

### When the project gets its own `specs/` or `planning/`

**A local plan stops working when the project gets files in `specs/` or `planning/`**, for
example after a `git pull`. Every command that needs the plan then refuses with
`mixed committed/local Taskrail state`, also `local promote`. The plan is still in
`.taskrail/local/`. There are two ways out:

- **Keep the plan private.** Hide the new directory in your worktree, here `specs/`:

  ```sh
  git sparse-checkout set --no-cone '/*' '!/specs/'
  ```

  Its files stay in the project, but you do not see them. The command replaces sparse
  checkout patterns that you already have. `git sparse-checkout disable` shows the files
  again, and the plan then stops again.
- **Move the plan into the project.** Commit your other work first. Then start a branch at
  the last commit without the directory, promote the plan there, and merge your branch:

  ```sh
  git switch -c add-plan <commit>
  taskrail local promote --apply
  git add -A && git commit -m "chore: add the plan"
  git merge <your-branch>
  ```

  Everybody who gets this branch sees the plan. If the project has a file with the same name
  as one of the plan, such as `specs/README.md`, Git reports a conflict that you resolve.

### An entry of an earlier local plan

A local plan adds a marked block to Git's exclude file, usually `.git/info/exclude`. All
linked worktrees share that file, and the block stays when a plan is promoted, or deleted,
for example by `git clean -fdx`. In a worktree with an unchanged block but no plan and no
`.taskrail/`, the commands above also fail with `not_initialized`. Taskrail cannot tell
whose plan it was, so the message names both possibilities: a plan in another worktree, or
one that was promoted or deleted. If a plan is missing, restore `.taskrail/` first.
Otherwise `taskrail init --local` starts a new, empty plan.

Commands that initialize local storage implicitly, such as `next`, start that plan too.
Their `local_initialized` warning then says that the plan is new and empty, and that the
entry of another one was there.

A new plan uses the block that is there and never adds a second one. Two cases extend it:
promotion had reduced it to artifacts and runtime, or `--with-skills` needs more rules.
Both are refused while Git lists a worktree that Taskrail cannot find, because it was moved
or deleted, or because it is the main worktree of a repository with a separate Git
directory. If Taskrail did not write the entry, or the block was changed, the start is
refused, and the message names the file.

With or without a block, a start is refused while its new rules would hide files that
another worktree has neither staged nor committed, such as the `.taskrail/config.yml` of a
committed plan. Commit them first. Without a block, a worktree that Taskrail cannot find or
read does not stop the start and is not checked. If you moved a worktree, or use a separate
Git directory, commit a new committed plan before you start a local one elsewhere.

### When another worktree stops a promotion

All worktrees of a repository share the exclusions that `local promote` removes. The preview
and `--apply` therefore refuse, without a write, while Git would then show a file of a local
plan in another worktree. The message names the worktree and a step:

| Other worktree | What to do |
|---|---|
| It has a complete local plan | Run the command in the message. It moves the plan into the Git directory of that worktree, as after a [branch switch](#a-local-plan-and-a-committed-plan-on-different-branches). To use the plan there again, first commit the promoted one, then run `taskrail status` there and follow its messages until it works. One of them asks you to edit the exclude file. If you do not need the plan, delete the path that the message names instead |
| It has other files of a local plan, or a damaged marker | Move the file away, or run `git add -f` on it if it belongs in a commit |
| It has skills that Git would show, and you use `--with-skills` | Promote without `--with-skills`, or do the same with the skills |
| It was deleted without `git worktree remove` | `git worktree prune`. If it is locked, run `git worktree unlock` first |
| It was moved | `git worktree repair <new path>` |
| Another repository is in its place | Move that repository away and run `git worktree prune`. If you promote in a copy of the whole repository, delete the record of that worktree in `.git/worktrees` of the copy instead |
| It is on a drive that is not mounted | Mount the drive |
| It is the main worktree of a repository with a separate Git directory | Promote there, or set `core.worktree` as the message says |
| Git cannot read it | Fix the cause that the message shows |

If Git cannot list the worktrees, promotion refuses too. These do not stop it: a worktree
without a plan, a committed plan, also one that is not committed yet, artifacts that an
earlier promotion left, and a local plan that was set aside. A later
`local promote --with-skills` checks only skills.

Git does not know every directory, so promotion cannot find a plan in these:

- The main worktree, if its separate Git directory is itself named `.git`. Set
  `core.worktree` to the path of the main worktree before you promote from a linked one. Do
  the same if `core.bare` marks a repository with a separate Git directory as bare.
- A copy of a worktree directory, or one that was moved by hand before its old path was used
  again.

`promotion_ready` in `local status` is `false` if the preview without `--with-skills` refuses,
and also if Git does not hide the local plan here. `violations` then has the reason.

### A local plan and a committed plan on different branches

Git treats the ignored `.taskrail/config.yml` of a local plan as disposable. A switch to a
branch with a committed plan, or a merge of one, replaces it without a warning, and a switch
back removes it. The local plan itself stays in `.taskrail/local/`. A worktree can use only
one of the two plans at a time, so commands refuse and print the steps for the current
commit as one shell command. On Windows, run it in Git Bash.

To use both plans without these steps, keep the worktree on a branch without the committed
plan, and check out the other branch in its own worktree, for example with
`git worktree add ../app-main main`.

| Situation | What the steps do |
|---|---|
| The committed marker is beside a complete local plan | Move artifacts of the committed plan back if they were set aside and `planning/artifacts` does not exist, then move `.taskrail/local` to `taskrail-local-plan` in the Git directory of the worktree |
| The marker is missing beside a complete local plan | Set artifacts of the committed plan aside if there are any, and create the local marker again |
| The local plan was set aside, and the branch has no plan | The same, and move the plan back before the marker is created. Until then, `init --local` and implicit starts such as `next` refuse too, so that no empty plan takes its place |
| Only untracked files in `planning/artifacts/` are beside a local plan | Move them to `taskrail-committed-artifacts` in the same Git directory. The message also has the command that moves them back |
| A complete local plan was set aside, and other files are in `.taskrail/local`, for example because a move to another file system was interrupted. Beside the committed marker, those files are not a complete plan | None. The message names both places. Compare them, keep the complete plan where the message says, and move the other one to a free name in the Git directory |

- The steps delete and overwrite nothing, and they stop if a destination exists. Follow the
  new message after every switch. A name that is taken gets a number, such as
  `taskrail-local-plan-2`.
- `git rev-parse --git-dir` prints the Git directory of the worktree. `git add -A` and
  `git clean` do not reach the files there. For a linked worktree, `git worktree remove`
  deletes them, and so can `git worktree prune` and `git gc` after the worktree was moved or
  deleted without Git. After a move, run `git worktree repair` first.
- Git has already replaced the old marker, so the new one has the default
  `implementation_review_max_rounds: 1`. If you had set another value, set it again.
- To start a new local plan while one is set aside, first give each `taskrail-local-plan`
  directory a name without that number scheme, such as `taskrail-local-plan-old`.
- After a merge of the committed plan, the local plan can stay set aside. Its task files are
  in `planning/tasks` there. To use it again, check out a commit from before the merge.
- The steps leave installed skills and `.git/info/exclude` alone. Only if the entry of
  local plans is gone from that file do they add it again before the plan comes back. If a
  promotion narrowed that entry, the message says which lines to change first.
- If a recovery is pending or the repository lock is held, that comes first, and the
  message names `taskrail lock status`. Beside the committed plan, `recover` refuses,
  because Git has since changed files there. Go back to the branch and worktree in which
  the command was interrupted, and run `taskrail lock status` there.

Every other mix is refused without steps. Examples are uncommitted specs or tasks of a
committed plan beside a local one, and a local plan in directories other than `specs` and
`planning`.

If a path has characters that a command cannot show, do the moves of the table by hand. A
restored local plan needs this `.taskrail/config.yml`:

```yaml
layout_version: 2
specs_dir: specs
planning_dir: planning
storage_mode: local
implementation_review_max_rounds: 1
```

## Machine output envelope

Every `--json` command — including the `start`, `complete`, and `block`
lifecycle writers — emits one versioned envelope: `schema_version`, the
canonical `command`, `warnings`, and exactly one of `result` or `error`. A
failure carries a registered `error.code` plus `details` recording whether the
operation committed and which paths it touched. That includes a flag the
command cannot parse, such as an unknown flag or a malformed value, wherever
`--json` appears among its flags. A `--json` after `--` or used as another
flag's value is not a request for machine output.

A `--json` command that takes no operand refuses one with `invalid_arguments`,
so `taskrail init sub/dir` writes nothing. `taskrail loop` refuses a child command
with `--json` the same way: a dry run starts no child, and an execution streams
the child's output. A command group such as `taskrail task` prints its help when
called alone or with `--help`, and otherwise refuses an unknown subcommand with
exit code 1 and a text error on stderr. That error is never an envelope, because
no command was selected.

This is the one-time v0.5 break from pre-v0.5 bare result objects: consumers
read command payloads under `result`, and there is no legacy-output switch.
`schema_version` versions the whole document, including result, warning, error,
enum, nullability, and semantic contracts, not only the outer member names.
Consumers must reject unsupported versions rather than decode an inherited shape
optimistically. The envelope does not change text output, which stays
human-oriented.

A local plan records the branch and commit it was made at. When the current history
does not contain that commit, commands with an envelope warn with `local_head_drift`:
once on stderr, and under `warnings` with `--json`. The plan may then describe other
source history. This happens, for example, on a branch that split off earlier, after
the commit was amended or rebased, or in a shallow clone without it. New commits,
other branches, and a detached `HEAD` that contain the commit do not warn, and neither
does a plan made before the first commit.

The warning changes no exit code and blocks nothing, `local promote` included.
`local status` never warns: it reports every drift in its result, including drift that
causes no warning elsewhere. There is no warning when Git cannot answer the question,
when flags or operands are refused before the command runs, while a recovery is
pending, or when the origin record is missing, damaged, or for another path. Each
command that a `loop` child runs is its own invocation and warns for itself.

On an invalid repository, `validate` exits non-zero and lists the same violations
in text output as under `--json`, one per line with unprintable characters escaped.

### Violations

A violation in a result or in `error.details` has a `code`, a `message`, and the
`path` of the affected file. `path` is `null` when no single file is the cause, as
in a dependency cycle, or when the file name is not valid UTF-8. The order is by
code, path, and message. `validate`, `task loop list`, `loop --dry-run`, and every
result with `validation` use these codes. The table gives no permission to edit
`STATE.md` or a task status by hand. The only exception is [several active
tasks](workflow/human-workflow.md#several-active-tasks), and only for a human
operator; an agent stops and asks.

After a killed `task rename`, [finish the rename](#finishing-a-killed-rename) before you
follow the table. It can cause several of these findings at once.

The `validation` of a result is what `taskrail validate` says directly afterwards. A
`--dry-run` and the preview of a layout 2 upgrade judge the change that they show;
`repair` and `recover` without `--apply` judge the current files. A successful write can
therefore report `valid: false`, also about older damage. Text output shows this verdict
only in some commands, so read `--json` or run `validate`.

A `verification_evidence_invalid` finding alone stops only a `task rename` that does not
clear it, reviewed imports, `local promote`, `loop`, and a `recover` that would complete
such an import or promotion. The layout 2 upgrade refuses a `STATE.md` that contradicts
its tasks, and `task loop list` exits 1. Other commands still work.

| Code | Finding | What to do |
|---|---|---|
| `not_initialized` | A required directory or file is missing | Restore it from Git or a copy. Without one, `taskrail init` creates the missing files if `.taskrail/config.yml` exists. In a [new repository](#new-repositories), start with `taskrail init` or `taskrail init --local` |
| `incompatible_layout` | `STATE.md` does not fit the layout version | Restore `STATE.md` from Git or a copy. Without one, save any notes in it elsewhere, because `taskrail repair --apply` deletes them, then run that command and `taskrail validate` |
| `unsupported` | A legacy `AUTONOMY.tsv` exists | Note its decisions, remove the file, then record them with `task loop` |
| `state_drift` | `STATE.md` disagrees with the task files about the current task | `taskrail repair --apply` |
| `task_unreadable` | A task file or the tasks directory cannot be read, a task file cannot be parsed, or `task loop list` finds no id in one | Fix the file; it can hide other findings |
| `task_id_conflict` | Two tasks share an id or a number; `path` names one of them | After a killed `task rename`, [finish the rename](#finishing-a-killed-rename). Otherwise, give one task a free number in its `id`, its file name, and the tasks that depend on it |
| `invalid_status` | An unknown status, or several tasks `in_progress` | Unknown status: restore the task file from Git or a copy. Two active tasks, and `current_task` names one: `taskrail block` and then `taskrail unblock` the other. `current_task` names a task that is not active: `taskrail block` that task first, and `taskrail unblock` it at the end. Three or more, or two with an empty `current_task`: no command helps, see [several active tasks](workflow/human-workflow.md#several-active-tasks) |
| `task_not_found` | A dependency names a missing task | After a killed `task rename`, [finish the rename](#finishing-a-killed-rename). Otherwise, restore the task, or delete the dependency in the file |
| `dependency_cycle` | Tasks depend on each other or on themselves | `task dependency remove`. If it refuses, because of a second cycle or finished tasks, delete the dependency in the file |
| `spec_ref_invalid` | `spec_ref` is missing or names no heading | `task repoint` if an open task names a wrong heading; otherwise correct the file |
| `policy_invalid` | The loop policy of a task is incomplete or misplaced | Delete policy lines outside the frontmatter. For a `todo` or `blocked` task, then use `task loop allow`, `hold`, or `clear`; for any other task, or if several tasks are affected, restore the files from Git or a copy |
| `artifact_reference` | A tracked file names a file in the ignored artifacts directory | Remove the path from the task file. In `STATE.md`, restore the file from Git or a copy, or run `verify` |
| `verification_evidence_invalid` | A verification report contradicts its task | Restore the report or move it out of the directory. If `STATE.md` does not match the task, run `verify` again |
| `repository_invalid` | Another rule about one file, such as a file of a layout 2 plan that is [a link](migration.md#a-plan-behind-a-link) | Read the message |

Import drafts that fail validation use `invalid_proposal`. Loop reports add codes for
the [child and its process](loop.md).

## Next-task selection and the active spec

Idle `next` selection is anchored to the active spec: it considers only `todo`
tasks whose `spec_ref` points at the active spec, so higher-priority older-spec
work is skipped rather than selected. When only older-spec work is runnable,
`next` reports no eligible task and lists the skipped tasks under `warnings`
(`skipped_non_active_spec`). An already-active task that points outside the
active spec is still returned so you can continue or resolve it, with a
`selected_non_active_spec` warning. Recover older work explicitly with
`start <id>`, or run `next --include-off-spec` for a one-shot pick that ranks
`todo` tasks across all specs and flags an off-spec selection (`off_spec` /
`selected_off_spec`). To move an off-spec task *onto* the active spec instead of
running it where it is, use [`task repoint`](#re-pointing-a-task-onto-another-spec-area).

## Recovery admission fence

All semantic command classes share one recovery admission fence. Retained or
malformed transaction state beneath the canonical repository runtime root makes
readers and writers fail with `recovery_pending`; no semantic result is printed
and writers do not begin. Git linked worktrees and committed/local storage share
the Git-common fence, while non-Git committed repositories use their root-local
runtime directory.

## Inspecting and clearing stale locks

Every Taskrail semantic writer holds one repository mutation lock: Git
worktrees place it beneath the Git common directory (so linked worktrees
coordinate) and non-Git repositories beneath `.taskrail/runtime/`. A writer
that dies abruptly leaves its lock behind, and Taskrail never clears a lock
automatically — PID, host, and age are evidence about an owner, never a lease
over it.

`taskrail lock status` is read-only: it reports either absence or the exact
owner metadata (lock ID, command, PID, host, start time, repository identity,
transaction, and — for delegated owners — executable and delegation-token
*digests*, never the token itself) plus the raw lock-file digest. It writes
nothing, so it is always safe to run against a lock a live writer holds. Its text
output ends with [the next step](#the-next-step-that-lock-status-prints). It is
also admitted through every retained recovery fence, parseable or not, because
its operands are the documented way out of an interrupted transaction and it
publishes no byte of the fence itself. Only a transactions tree that cannot be
read, or that moves while the lock is inspected, refuses.

Delegated loop lifecycle writers authenticate the same task-scoped grant that
the loop issued, then narrow it to their exact command, task fields, and
transaction paths. The task-directory and selected verification-artifact
prefixes let a child use runtime-generated verification destinations without
exposing the grant or expanding its authority. Once the loop that owns the lock
is provably dead on the same host, they refuse with `delegated_write_refused`
([limits](loop.md#what-happens-when-the-coordinator-is-killed)).

Every other writer refuses with `delegated_write_refused` as soon as it would
take the lock itself, whether or not a lock exists. Executing `loop` refuses too,
even when only `TASKRAIL` is set, but reports `repository_invalid` or an earlier
preflight code such as `lock_held`. `recover`, `review publish`, `task author`,
`task release`, `task dependency add/remove`, and `task loop allow/hold/clear`
refuse their previews as well; read-only commands and the other previews keep
working.

A process counts as delegated when any of the loop's `TASKRAIL_DELEGATION_*`,
`TASKRAIL_FOLLOWUP_*`, or `TASKRAIL_EXECUTABLE_SHA256` variables is set, even to an
empty value. This holds in every repository, so `init` in a scratch directory
refuses as well.

`lock clear` is the exception and stays available to a delegated process: it
changes no tracked file, and clearing a dead coordinator's lock gives the child no
writer it did not have. Leave it to an operator all the same. An owner on another
host or in another PID namespace is not provably alive, so clearing its lock can
let another writer run beside it.

`taskrail lock clear <lock-id> --expect-sha256 <digest>` is the guarded
compare-and-delete for an abandoned lock: it removes only the unchanged lock
record named by both the ID and the digest observed via `lock status`, refuses
when the bytes moved on (`source_changed`), when no lock matches the expected
digest (`invalid_digest`), and when the recorded PID is in use on this host and
nothing proves that the owner is gone (`lock_held`).

After a crash, another process can have the recorded PID, for example after a
reboot or a container restart. `lock status`, `lock clear`, and `recover
--take-over-lock` get past a PID that is in use only when both of these hold:

- Nobody holds the kernel file lock on the record. A writer takes it before its record
  is complete, and the system drops it when the writer ends. Windows has no such lock,
  so only the second point counts there.
- The process with that PID has exited but was not collected yet (a zombie), or it
  started more than two seconds after the lock.

If either cannot be established, the owner counts as alive. This is always so on a
filesystem without file locks. On Linux it is also so for the lock of any command but
a loop with a started child, unless the repository is on ext4, XFS, Btrfs, F2FS, ZFS,
tmpfs, or overlayfs: a network or FUSE mount may not show the file lock of a running
owner. Run these commands through the same mount as the owner for the same reason.
The age of a lock alone never clears it.

Neither command accepts a lock record that it cannot read. Make sure that no
Taskrail process is running in any linked worktree, then move the file that the
error names away by hand.
Clearing ownership never removes retained transaction data sharing the lock
root. A pending recovery fence still refuses `lock clear` (`recovery_pending`).

### The next step that `lock status` prints

The recorded transaction ID does not say whether a transaction exists: a loop
always records one and never retains it. The text output therefore looks at what is
retained and prints only a step that works. The errors `recovery_pending` and
`lock_held` point to it, unless they name the cause and the way out themselves.
`--json` reports the lock alone.

| State | Printed step |
|---|---|
| The recorded PID is in use on this host, and nothing proves that the owner is gone | No command. Wait until it has finished. If you know that the owner is gone, move only the lock file away by hand, then run `lock status` again |
| Nothing is retained | `lock clear`, on the condition that the owner is gone |
| Nothing is retained, but `lock clear` refuses the repository | `unknown` with the reason. Fix that, then `lock clear` |
| `recover` accepts the lock's transaction | `recover`, on the same condition |
| `recover` refuses the lock's transaction | `unknown` with the reason. `recover` first, and `lock clear` only when nothing is retained any more |
| It refuses because the transaction changed another linked worktree | Run `lock status` in that worktree |
| `recover` refuses, and the worktree that the lock recorded is not found | `unknown` with one step each for a worktree that was moved here, moved elsewhere, or removed. Without the worktree, no command can finish the transaction |
| `recover` refuses an unfinished `init --local` because directories of `.taskrail/local` are gone, as older versions could leave it | `unknown`. Move the files of that transaction away and keep them, then `init --local` again. If a lock is held, `lock clear` comes first |
| Only a temporary file of the lock's transaction is retained | `recover`, on the same condition. It removes the file |
| Only other `.taskrail-durable-*` files are retained | `unknown`. Move them away and keep them, then `lock clear` |
| Something else is retained | `unknown`. Move only the lock file away, then run `lock status` again |
| No lock, and `recover` accepts the retained transaction | `recover` without the takeover flags |
| No lock, and `recover` refuses it or something else is retained | `unknown` with the reason, and the same advice without the lock |

Never delete the transactions directory that an `unknown` step names: it can hold
the only copy of your files. For an owner on another host, the output says that
Taskrail cannot check it; make sure there that the process has exited.

## Recovering retained transactions

`taskrail recover <transaction-id>` is the one command the recovery admission
fence admits. It previews exactly one mechanically safe action derived from the
retained journal evidence and the complete current snapshot set —
`restore_original` (put back the recorded originals, changing only components
still equal to the recorded candidate bytes), `accept_candidate` (keep a
complete, command-validated candidate), or `clear_fence` (nothing semantic was
published) — and never Git reset, checkout, or semantic inference. Preview is
read-only and reports the typed whole-set evidence; `--apply` performs exactly
the previewed action and is itself interruption-safe, so an interrupted apply
can simply be retried. When the interrupted writer left its mutation lock, run
`lock status` and then the `recover <transaction-id> --take-over-lock <lock-id>
--expect-sha256 <digest>` command that it prints. Both
operands are required in preview and apply; the recorded lock transaction must
match the requested transaction. Preview leaves the lock and fenced bytes
unchanged. Apply compare-and-deletes that unchanged lock, acquires recovery
ownership, rechecks the complete transaction snapshot, and performs only the
previewed action. An owner whose PID is in use here refuses with `lock_held` unless it is proven gone; a
different-host owner is never inferred dead, so its exact operands are the
operator's explicit authorization.

Commands that `recover` covers write each file under a temporary name first,
`.taskrail-durable-` and 32 hex digits, in the directory of its destination.
`recover --apply` removes the ones that a killed command left, and a command that fails and
undoes its changes removes its own. The name proves which
transaction wrote the file, and whether the file was finished and still has the same
bytes. An unfinished file is removed whatever it holds. If a finished file has other
bytes, `recover` refuses with `write_conflict`, keeps the file, and asks you to move it
away. Files whose name proves nothing stay where they are, with one exception: a second
name of a file in the same directory, which is what older versions left between two steps.
If such a file causes the refusal `mixed committed/local Taskrail state` or `contains
adopter-owned content`, for example because an older version recovered the project, the
message usually names it and says to move it out of the worktree.

Recovery requires the repository mutation lock, acquired naming exactly the
retained transaction: any holder — live or abandoned — refuses with `lock_held`
before evidence is read, and the held lock is left untouched. Unexpected bytes,
a substituted directory, or a mixed set that matches neither recorded state
refuse with `write_conflict` and preserve every byte plus the complete
evidence. An `accept_candidate` derivation additionally requires the owning
command's registered recovery validator; a command that has not shipped one
refuses with `validation_failed` rather than letting the binary choose
semantic content on a writer's behalf. Snapshots carry each path class exactly:
managed logical paths stay logical in local storage (a physical overlay
location is never published as semantic data), skill and runtime destinations
are worktree-physical, and Git metadata such as the exclusion store is a
canonical absolute path.

## Coverage vs gap analysis

`coverage` and `coverage --gaps` sit one word apart and answer different
questions — keep them distinct:

- `coverage` answers **"is this spec area linked to any task?"** — decomposition
  coverage, orphan tasks, and two-directional drift.
- `coverage --gaps` answers **"does a *covered* area lack a verification/companion
  task, have a dependency-graph anomaly, or look under-decomposed?"** — it emits
  structural candidates (`missing-verification`, `dependency-anomaly`,
  `under-decomposed-area`) over areas that already have tasks.

Both are **read-only** — they never write `STATE.md` or task files and never make
`validate` fail — and **advisory** by default. `--gaps` opts into gating only
through `--fail-on <category>`, which exits non-zero when a signal of that
category is present (mirroring `coverage --min`); the report itself is
unchanged.

The hard limit: `--gaps` is **mechanical only**. It reports count, graph, and
state signals — never a semantic "this needs a test" judgement. Its signals are
**candidates, not violations**: false positives are expected, and each one is
something a human or agent inspects and promotes into a real task, not a rule the
repo broke. For the semantic half — "is this area *actually* missing work?" — use
the `taskrail-gap` skill, which layers agent judgement on top of these structural
candidates.

## Statistics for the active spec

`taskrail stats` counts every task of the repository. `taskrail stats --active-spec` counts
only tasks whose `spec_ref` points at the active spec:

```sh
taskrail stats --active-spec
taskrail stats --active-spec --format mermaid   # or dot
```

The last lines name the spec and say how many tasks were counted, how many were left out,
and how many of the left-out tasks are dependencies of counted tasks. In a graph, these
dependencies stay visible and are marked `[off-spec context]`. A `spec_ref` that is
malformed, or that names a missing heading of the active spec, is listed under
`spec_ref issues`. With `--json`, `result.scope` has the same facts; without `--active-spec`
it is `null`. Like all of `stats`, the option writes nothing.

## Review stages

Taskrail keeps mechanically testable state separate from agent or human semantic
review. Current `coverage`/`coverage --gaps` report structure; `validate` checks
repository invariants; `verify` runs no checks and
[records an attested result](#what-verify-records) for one task. v0.5 has these
separate stages rather than one overloaded "review":

- post-spec consistency, gap, addition, and adversarial lenses before decomposition;
- one existing-task review for alignment, dependencies, acceptance, and evidence;
- adversarial review of an unpublished ImportDraft v2 task set, with at most two
  fresh-context passes before digest-bound publication and exact-body apply;
- separate implementation review before completion and passing verification; and
- post-implementation workflow-adversarial probes with bounded review memory.

Semantic findings never become `validate` violations automatically. Humans adopt
accepted changes through the bounded task/spec/import commands. Publisher-backed
review prompts may be replaced whole-file at repository scope; their durable leaf
artifacts record the exact prompt template resolution without claiming that
Taskrail observed or certified the external review process. Implementation review
remains instructed by the separate `task-implementation` flow and is outside
review-artifact publication.

### Keeping published reviews exact

Taskrail compares published reviews byte for byte. In committed storage, Git can
convert their line endings when it writes the files again, for example in a clone or
after a branch switch with `core.autocrlf=true`, the usual setting on Windows. The
next workflow review, decomposition publication, or reviewed import then refuses,
although `git status` is clean.

To avoid this, set up two lines in `.gitattributes` before the first publication.
First remove the files, so that Git writes them again later:

```sh
git rm -r -q -- planning/reviews specs
```

If this reports local changes, stop and save them first, for example with
`git stash push -- planning/reviews specs`. The checkout below discards them. Then add
these as new lines at the end of `.gitattributes`:

```gitattributes
planning/reviews/** -text
specs/** -text
```

Restore the files with the new rule, and commit it:

```sh
git add .gitattributes
git checkout HEAD -- planning/reviews specs
git commit -m "Keep exact line endings" -- .gitattributes
```

- Use the configured `planning_dir` and `specs_dir`, and put a pattern with a space in
  double quotes. Leave a directory without committed files out of the two directory
  commands, but add its line.
- The `specs` line is for spec reviews and decompositions, which also bind the exact
  spec. If a published spec review was made of a spec with CRLF, that spec must stay
  CRLF: leave `specs` and its line out.
- Do not commit the lines first. Git does not rewrite files that are already checked
  out, and it can then show every converted file as modified. That can also happen when
  you pull the lines. Do not commit those files, because that stores the converted
  bytes. `git diff --ignore-cr-at-eol` shows only real changes. After a stash,
  `git stash show --numstat --ignore-cr-at-eol` lists the files that you changed, and
  `git restore --source=stash -- <file>` gets one back. Save it with LF line endings.
- A `.gitattributes` in a subdirectory can override these lines.
- A rule such as `* text=auto eol=lf` that keeps LF everywhere works too, and local
  storage is not affected.

When a refusal is caused only by converted line endings, it names a converted file and
prints these steps for the directories it needs. If the last commit itself holds a file
with CRLF, a checkout cannot restore it, and the steps also say to save that file with
LF. A file that is not committed, or that differs from the last commit in any other way,
is refused without steps.

### Publishing a workflow review

Stage `report.json` as the only file of the ignored directory
`<artifacts-dir>/review-proposals/workflow-adversarial/<review-id>/`, then
preview and publish it. A review id has 1 to 128 bytes: lower-case ASCII letters
and digits, with single hyphens between them. `prompt render` refuses any other
id and names it.

```sh
taskrail review publish --type workflow \
  --proposal <artifacts-dir>/review-proposals/workflow-adversarial/<review-id> \
  --memory <planning-dir>/reviews/workflow-adversarial/INDEX.json \
  --destination <planning-dir>/reviews/workflow-adversarial/runs/<version>/<review-id>.json \
  --spec <version> --expect-spec-sha256 <digest> \
  --expect-head <full-object-id> --expect-product-sha256 <digest> \
  --expect-memory-absent --dry-run   # later runs: --expect-memory-sha256 <digest>
```

Repeat the command without `--dry-run` to publish. `status --json` reports
`<artifacts-dir>`. The memory and destination paths are logical in both storage
modes. `prompt render` names the staged file with `--review`; `review publish`
refuses that flag.

The product digest covers the `HEAD` tree without the complete
`<planning-dir>/reviews/` directory (`planning/reviews/` by default), so
publishing any review leaves it unchanged. Committed storage reads the selected
spec from that same tree. Local storage reads it through active storage, because
Git does not hold it. A changed spec, product file, `HEAD`, or memory refuses
with `source_changed`. The `taskrail-workflow-adversarial` skill defines the
digest framing and the report.

**Run workflow reviews on one branch only.** Finding numbers such as `WF-000001` are unique
on one line of history. Two branches can give the same number to different findings, and
`validate` does not notice that. If `INDEX.json` conflicts in a merge, keep the index and the
reports of one side, delete the reports that only the other side added, and review their
surfaces again under new review IDs.

## The slug-in-id invariant

A task's `id` and its filename are two encodings of one identifier: `validate`
enforces `filename == "<id>.md"`, so a slugged filename requires a slugged id.
`task new` produces that pairing directly — `--title "X"` derives a slug and
writes `T-<n>-x-slug` with a matching `T-<n>-x-slug.md`, `--slug` overrides the
slug source, and passing neither keeps the bare `T-<n>` / `T-<n>.md` form. Every
case passes `validate` with no follow-up edit. Accented letters transliterate to
ASCII first, so `--title "Über Fußball"` yields `T-<n>-ueber-fussball` and
`--title "Łódź Điện"` yields `T-<n>-lodz-dien` rather than a mangled slug — however
your keyboard encoded the accent. Title-derived slugs keep only complete tokens up
to the roughly 50-character cap; if the first token alone exceeds the cap, the
bounded bare-id fallback is used instead of cutting that token. If the value you
pass normalizes to no slug at all (`--slug ""`, `--slug "!!!"`,
a fully non-Latin title), the bare `T-<n>` id is written and a warning naming the
source goes to stderr — `--json` on stdout stays clean.

Because the id and filename move together, you cannot rename a file for
readability on its own. A bare `git mv T-<n>.md T-<n>-add-slug.md` changes only
the filename, leaving the frontmatter `id:` as `T-<n>`, so the next `validate`
fails with `task <id> filename must be <id>.md`. The fix is `task rename`, which
re-slugs atomically: it rewrites the `id:` field, renames the file, repoints the
body's `# <id> <title>` heading, rewrites every inbound `dependencies:` reference
to the task, moves the task's `STATE.md` `current_task` pointer, blockers entry, and
last verification summary to the new id, re-projects `STATE.md`, and re-runs
`validate`. A `next_action` moves too when it is exactly `Resolve blocker on <id>`,
or, for the active task, `Implement <id> and run targeted tests` or
`Continue task <id>`; any other text stays as it is. Existing verification reports
stay unchanged under `planning/artifacts/verify/<old-id>/`, where `validate` no
longer checks them; the next `verify` writes under the new id and continues the
chain. The coupled change publishes through one locked transaction as plain
filesystem operations — nothing is staged through Git — so a collision, a concurrent
edit, or a handled failure leaves the tree either fully renamed or untouched.

```sh
taskrail task rename <task-id> --slug add-slug  # or --title "Add slug"; --dry-run previews
```

Rename is symmetric with creation: an explicitly empty selector, or one that
normalizes to no slug, strips
the slug instead of failing, renaming `T-<n>-<slug>.md` back to `T-<n>.md` (with
the same stderr warning), so a bad slug can be undone. The length cap is
symmetric too — a `--title`-derived slug is capped the same way `task new`
caps it, while an explicit `--slug` is normalized but not length-capped.

`task rename` re-encodes the identifier only: it changes the id/slug and filename
but never rewrites the `title:` frontmatter field. Re-slugging a task and
retitling its human-readable title are distinct operations, and there is no
`task retitle` command in this version — so `task rename --title "New Title"`
derives a new slug and leaves the title unchanged, by design. To change the
visible title, edit the task's `title:` field directly.

`--dry-run` writes nothing, and its reported validation previews the state the
rename *would* leave behind, not the one it would replace — so re-slugging to heal
a `filename must be <id>.md` drift answers "would this fix it?". The preview covers
the whole change set (id, filename, inbound dependency refs, and the `current_task`
pointer, blockers entry, next action, and last verification summary when they name
the task); violations the rename does not touch still show up.

The rename itself refuses to write while any violation would remain. If the
violation is a verification report that contradicts its task, move that report out of
`planning/artifacts/verify/<task-id>/`; a missing report is valid. If `STATE.md`
does not match the last verified task, run `verify` again. A rename and its dry run
also refuse task frontmatter that they cannot rewrite safely, for example an `id` on
the line after its key.

### Two tasks with the same number

Two people who each run `task new` on their own branch can get the same number. Git merges
the two files without a conflict, but then `validate` reports `share numeric id prefix`, and
loops refuse to run. No command changes a number, so give one task a new one by hand:

1. Choose a task that is not finished. If it is blocked, run `taskrail unblock <task-id>`; if
   it is in progress, run `taskrail task release <task-id> --reason "..."`. Otherwise its old
   ID stays in `STATE.md`.
2. Rename its file to the next free number, for example from `T-003-add-search.md` to
   `T-007-add-search.md`.
3. Replace the old full ID with the new one in the `id` and the heading of that file, and in
   the `dependencies` of each task that needs it.
4. Run `taskrail repair --apply` and `taskrail validate`, then commit.
5. If the task was blocked, block it again.

If both tasks are finished, do steps 2 and 3, then run `taskrail verify` for the renamed task
again, because `STATE.md` can name its old ID, and go on with step 4.

### Finishing a killed rename

A `task rename` that is killed, for example with `SIGKILL`, can stop halfway. It changes
the file with the old `id` last, so there is always at least one complete task file.
`validate` can then report `task_id_conflict`, `task_not_found`, `invalid_status`,
`state_drift`, or `verification_evidence_invalid`, or a valid state. Until you have finished
these steps, run no other command that changes the plan.

1. Run `taskrail lock status`. If the lock is still held, follow the step that it prints.
2. Look for a task file whose `id` is still the old one, in `planning/tasks/`, or in
   `.taskrail/local/planning/tasks/` with local storage. If there is none, the rename is
   complete. Go to step 5.
3. If another file already has the new `id`, first copy any edits that you made in it after
   the kill into the file with the old `id`. Keep the old id there, also in the heading.
   Then delete the file with the new `id`, edited or not.
4. Run the same `task rename` again. It also finishes the dependent tasks and `STATE.md`.
5. Run `taskrail validate`.

Do not delete the file with the old `id` instead: other tasks can still depend on that id.

## Re-pointing a task onto another spec area

After `spec activate`, open tasks still pointing at the previous spec are off-spec:
`next` skips them, `status` lists them under the active-spec drift breakdown, and
`next --include-off-spec` recovers one to run where it is. To move an open task
*onto* the active spec instead, `task repoint` rewrites its `spec_ref` — the one
edit that would otherwise mean hand-editing frontmatter.

```sh
taskrail task repoint <task-id> --area status-active-spec-drift-breakdown  # active-spec anchor
taskrail task repoint <task-id> --spec-ref specs/v0.2.0.md#some-area       # explicit, cross-spec
taskrail task repoint <task-id> --area some-area --dry-run                 # preview, writes nothing
```

`--area` resolves the anchor against `STATE.md`'s active spec exactly as `task new
--area` does, so an unknown anchor fails before any write and points at `spec show
<active-version> --anchors`. `--area` and `--spec-ref` are mutually exclusive.

`--dry-run` writes nothing, and its reported validation previews the state the
repoint *would* leave behind, not the one it would replace — so previewing a fix
for a broken `spec_ref` answers "would this make the repo valid?". Violations the
repoint does not touch still show up.

Repoint re-encodes one reference field: it never touches the id, slug, filename,
title, status, or dependencies, and never rewrites another task file. It is not a
status mutator and not a bulk migrator. Completed and cancelled tasks are delivered
history and are rejected. Because it re-projects `planning/STATE.md`, run `git
status` afterwards and stage the regenerated file with the change.

## Applying a reviewed task body

After an external review accepts body-only changes, apply its exact three-section
proposal to a `todo` task with the digest shown by `task show --json`:

```sh
taskrail task author T-215-apply-reviewed-bodies --body reviewed-body.md --expect-sha256 <task-sha256> --dry-run
taskrail task author T-215-apply-reviewed-bodies --body reviewed-body.md --expect-sha256 <task-sha256>
```

The proposal is repository-relative UTF-8 Markdown containing exactly non-empty
`## Description`, `## Acceptance`, and `## Verification Notes` sections in that
order. It cannot contain frontmatter, an H1, `## Implementation Notes`, another
level-two heading, or reside under `planning/artifacts/`. A code fence that is never
closed is refused with `invalid_proposal` and the line where it opens, because it
would hide the headings after it. `review publish --type decomposition` and the
reviewed import refuse such a body too. Apply takes the writer lock and rechecks
the target bytes and `todo` status before atomically replacing only those sections.
Frontmatter, the H1, and Implementation Notes remain exact; `STATE.md` is not
rewritten. Dry run and apply report the same candidate SHA-256
values and unified diff, while a stale digest or concurrent edit refuses without
writing.

Put an opening fence on its own line, indented by at most three spaces. Taskrail does
not see one that follows a list marker, as in ``- ```sh``. It then takes the closing
fence for an opening one, so it can refuse the body, also for a missing section.

A task file that already has an open fence, for example from an older version, stays
readable and is not changed. `validate` does not report it, but a loop can reject
correct work on it with `selected_task_mutation`. Before you start the task, close the
fence in the task file with an editor: after the last line of the code, add a line with
the same characters, at least as many as open it. If the opening fence follows a list
marker, do not add a line, but move that fence to its own line. Then run
`taskrail validate`, and with committed storage commit the file. `task author` cannot
make this repair if the fence hides a section heading; it then names the line in the
file.

## Releasing interrupted active work

When a direct operator deliberately gives up an interrupted or rework-pending
active task, release it rather than inventing a blocker or cancelling it:

```sh
taskrail task release T-217-release-interrupted-active-work-safely --reason "rework the candidate"
taskrail task release T-217-release-interrupted-active-work-safely --reason "rework the candidate" --dry-run
```

Release accepts one exact full-ID `in_progress` task and a trimmed portable reason
of 1 through 512 bytes. It records that reason in Implementation Notes, returns the
task to `todo`, preserves its completion/verification and loop-policy metadata, and
clears both active-task fields only when they consistently name the target. The
candidate reprojects `STATE.md` from the remaining blocker ledger. `--dry-run` is
read-only and reports its exact selected-task candidate digests; apply reports the
exact bytes it publishes. The timestamped note means separate invocations can have
different after digests.

Release is deliberately distinct from `block`, which records a real impediment;
`unblock`, which resumes an already blocked task; cancelled terminal history; and
automatic continuation, which never invokes release. Stale, missing, unrelated, or
contradictory active pointers refuse instead of being cleared, and delegated loop
children cannot release work.

## Editing one dependency edge

Use exact full persisted task IDs to apply one accepted dependency-review change:

```sh
taskrail task dependency add T-010-api T-009-model --dry-run
taskrail task dependency add T-010-api T-009-model
taskrail task dependency remove T-010-api T-009-model
```

The target must be `todo`, `in_progress`, or `blocked`. Add appends without
reordering and rejects missing, self, duplicate, cancelled, or cyclic edges;
remove rejects an absent edge. Both operations preserve all other task bytes,
transactionally publish the task with a reprojected `STATE.md`, and support the
common `--json` envelope.

The list may be indented or not, and may have comments, blank lines, and quoted
entries. An edit usually adds or removes one line. Some edits rewrite the whole field
without its comments, for example adding to an empty list, removing the only entry,
editing an inline `[...]` list, or removing an entry that is quoted or has a comment
on its line.

If the edited file would not load with exactly the reported dependencies, or a field
would be lost, the command and its dry run refuse and write nothing. For example,
`add` refuses when the last entry is on the line after its dash.

**A follow-up from `verify --create-followup` depends on the task that it came from.** If a
blocked task needs the follow-up first, they wait for each other, and `next` selects
neither. Turn the dependency around, in this order:

```sh
taskrail task dependency remove <follow-up> <blocked-task>
taskrail task dependency add <blocked-task> <follow-up>
```

After the follow-up is done, run `taskrail unblock <blocked-task>`.

## Import drafts

Bootstrap drafts from rough notes without any LLM — preview first, then apply:

```sh
taskrail import notes.md --to tasks > draft.json   # write the structural task drafts to a file
taskrail import notes.md --to tasks --emit-prompt  # or print an agent prompt for a richer draft
taskrail import --apply draft.json                 # check the draft and write real files
taskrail validate                                  # check the whole plan
```

The structural draft has no `spec_ref`. Add one to each task before you apply it, such as
`"spec_ref": "specs/v0.1.0.md#summary"`; apply refuses a task without it.

**Run `taskrail validate` after every apply.** Apply checks the tasks and the spec of the
draft, not whether existing tasks still fit the new spec. If one does not, the text output still
says `wrote spec` and the exit code is 0. With `--json`, `result.validation` has the finding.

Apply holds the repository mutation lock, snapshots the draft and every consumed
or destination path, validates the complete spec/task/state candidate, and then
publishes it as one transaction. A source or destination race refuses with
`write_conflict`; handled publication failures roll back unchanged candidates
and preserve any external edits with common transaction evidence. A successful
result names only the spec and tasks that were committed.

Apply never replaces an existing spec, even one that an earlier import wrote. The
draft's `source` names the file: `notes/v0.2.0.md` becomes `specs/v0.2.0.md`. If
that path exists and the draft has `spec_sections`, apply refuses with
`destination_exists` and writes nothing. The preview and `--emit-prompt` do not check
this. To import the same source again:

- For a new version of the spec, move or delete the old file, then apply. Run
  `taskrail validate` afterwards. If the new version lacks a heading that a task refers
  to, use `task repoint` for an open task and restore the heading for a finished one.
- To keep the spec and create only the tasks, remove `spec_sections` from the draft,
  then apply. Each `spec_ref` must name a heading that the existing spec has.
- If the existing file is a different spec, change `source` in the draft and each
  `spec_ref` that names the new spec, then apply.

If some of the draft's tasks already exist, take their entries out of the draft first,
because import does not recognize them and would create them again. Where another entry
depends on the `key` of one, put the complete ID of the existing task there, such as
`T-012-some-slug`. Keep the task files.

A killed apply can leave only some of its tasks, with or without the spec, which can
be empty. Run `lock status` and the command that it prints, compare `planning/tasks/`
and the spec with the draft, delete an empty spec and any leftover `.*.repotx-*` file,
and then import what is missing as described above.

### Reviewed decompositions

A decomposition published with `review publish --type decomposition` is imported
by its logical paths and exact digests. Preview it, then apply it:

```sh
taskrail import <published>/draft.json \
  --expect-sha256 <draft-sha256> \
  --review-manifest <published>/manifest.json \
  --expect-review-sha256 <manifest-sha256>
taskrail import --apply <published>/draft.json \
  --expect-sha256 <draft-sha256> \
  --review-manifest <published>/manifest.json \
  --expect-review-sha256 <manifest-sha256>
```

`<published>` is `planning/reviews/decomposition/<version>/<session>` in committed
and in local storage; a physical `.taskrail/local/` path is refused. Run
`review show <path> --json` on each file to read its digest.

The preview checks the same inputs and the same resulting tasks as the apply,
takes no lock, and writes nothing. It cannot tell whether the apply will get the
lock or can write its files. Both report the same tasks and resulting coverage;
`applied` in the JSON result tells them apart. The three flags belong together:
a partial set, or one combined with `--emit-prompt` or a `--to` target other
than `tasks`, is `invalid_arguments`.

If an apply is killed after it began to write, run `lock status` and then the
`recover` command that it prints. That previews the recovery and prints the command
with `--apply` that finishes or undoes the whole import.
