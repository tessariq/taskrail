# Layout Upgrades

Taskrail stamps an adopted repository with a layout marker. A repository whose
marker sits at layout 1 upgrades to layout 2 through a gated, recoverable
`init --apply`. This page holds that contract; the
[README](../README.md) covers ordinary adoption via `init` and `retrofit`.

## The preview writes nothing

A plain `taskrail init` on a layout 1 repository reports every operator decision
the upgrade resolves before anything can apply:

- the complete candidate paths (marker, schema-2 state, preserved task files,
  notes sidecar),
- the worktree-root `.gitignore` candidate — the same marked artifacts-ignore
  block a fresh committed init writes, appended after unrelated user rules and
  skipped entirely when an equivalent user rule, the Taskrail block, or a
  deliberate negation already manages the artifacts directory,
- committed storage and the default broad review-round maximum,
- decoded continuation notes with their applicable `extract`/`drop` choices,
- each installed skill's classification — parity mirrors stay marker-free;
  stamped copies normalize through a forced refresh,
- each packaged skill that the refresh also [installs](#new-skills).

Earlier builds could leave a project with only the layout 1 marker after a failed or
killed first `init`, with or without an unused `STATE.md`. The upgrade also creates
the starter files that such a project lacks, and the preview lists them. In a project
in use it creates only a missing `specs/README.md`. A missing `STATE.md` beside tasks
or a missing active spec is lost work, so the upgrade names it and refuses. It also
refuses a [plan that Git still has](#a-plan-that-git-still-has).

A blocking state refuses with actionable guidance instead of previewing: an
`AUTONOMY.tsv` legacy entry at the configured planning path, an unsafe notes
destination, a [plan](#a-plan-behind-a-link) or installed skills
[behind a link](#skills-behind-a-link), or a divergent or conflicting skill copy. Preview and apply also
refuse while Git [ignores the marker](commands.md#when-git-ignores-the-marker)
and does not track it.

## Applying is gated

`taskrail init --apply` requires:

- `--confirm-quiescent` — your assertion that every older Taskrail process able
  to touch this repository or its linked-worktree storage has stopped;
- exactly one of `--extract-continuation-notes` or `--drop-continuation-notes`
  when decoded notes exist, and neither when they do not;
- the combined `--with-skills --force` whenever stamped skill copies require
  normalization, next to `--confirm-quiescent`. The upgrade first saves each edited copy beside the skill as
  `<file>.bak.<time>`; the preview marks these copies, and the apply lists the
  backups. Under `--json`, the preview does not mark them, and the apply lists each
  backup in `writes` with kind `skill`. A copy counts as edited unless it matches
  v0.4.0 or this version, apart from the version stamp and line endings.

## New skills

An upgrade with `--with-skills` also installs the packaged skills that are missing, such as the
five that v0.4.0 does not have: `taskrail-loop`, `taskrail-sdd-handoff`, `taskrail-spec-review`,
`taskrail-task-review`, and `taskrail-workflow-adversarial`. If an installed skill needs the
refresh, as in every v0.4.0 project with skills, the preview lists each new file with `create`.
Otherwise the preview cannot know that you will ask for skills, so only the apply lists the new
files and checks whether something is in their way.

- If only one of `.agents/skills` and `.claude/skills` has packaged skills, only that one gets the
  new ones. If neither has any, both get all of them.
- A packaged skill that you deleted comes back, as with every `init --with-skills`. Delete it again
  after the upgrade if you do not want it.
- If a file of yours is in the way of a new skill, the upgrade refuses and names it. One with a
  Taskrail version stamp counts as an installed skill, so an edited one is saved first.

An upgrade without `--with-skills` installs none. To add them later, run
`taskrail init --with-skills`.

## A plan that Git still has

Preview and apply refuse with `repository_invalid` if the Git index or the current commit has
`STATE.md` or a task file that is missing in the worktree, for example after `rm -r planning` or
in a sparse checkout. Otherwise the upgrade could create an empty plan, and your next commit
would record the loss. The message names up to ten of the files; with `--json`, `paths` lists
every missing file of the planning directory. It also prints the commands that restore them. They
replace no file that exists, and keep staged edits. If no command is safe or sure to work, for
example because of a file name, a conflict, or a file in the way, the message asks you to restore
the files with Git yourself. A sparse checkout whose pattern file was edited by hand can refuse
the command; correct the patterns then.

If you moved or removed the files on purpose, commit the removal first. Without a repository, or
if the files were never staged or committed, nothing tells a lost plan from a new one, so the
upgrade goes on. If Git does not answer, the upgrade refuses only if `STATE.md` is missing.

## A plan behind a link

v0.4.0 accepts a plan with links in it, but commands that change a layout 2 plan refuse them.
Preview and apply therefore refuse with `repository_invalid` if one of these is a symlink or a
Windows junction:

- `.taskrail`, the specs directory, or the planning directory
- `specs/README.md`, the active spec, or a spec that a task refers to, also if a directory on
  the way to it is a link that leads out of the repository
- anything in `.taskrail` or the planning directory, because the upgrade reads both completely

For each link that the message names:

1. Delete only the link.
2. Put a copy of what it led to in its place, if that exists. A link that is no `STATE.md`, task,
   or spec can also move out of the planning directory instead.
3. Run the command again.

If something still uses the file that the link led to, you can replace that file with a link to
the copy.

On layout 2, `validate` reports a linked `STATE.md`, task, or spec of the list, and `loop` does
not start. On layout 1, it accepts these links, except for the active spec. No command accepts a
linked `.taskrail`, specs directory, or planning directory. A file with a second hard link in
`.taskrail` or the planning directory also stops the upgrade, but only `--apply` notices it.

## Skills behind a link

Taskrail does not install or refresh skills through a link, such as a `.claude/skills` that
links to `../.agents/skills`. This covers a symlink and a Windows junction at `.claude`,
`.agents`, either `skills` directory, one skill, or one of its files. The upgrade, `init
--with-skills`, `init --local --with-skills`, and a refresh with `--force` then refuse with
`path_blocked` before any write, and name each link and its target. `local promote` does so
for a linked directory. To keep each link:

1. From the last link in the message to the first, delete only the link, and put a copy of
   what it led to in its place, if that exists. Links inside the copy must still lead to the
   same place, so adjust relative ones.
2. Run the command again. If it is a preview, also apply the change.
3. From the first link in the message to the last, move what is now in its place to where it
   led, replace what is there, and create the link again. If it led to another link that the
   message does not list, keep that one, and use the place where it leads. If you adjusted
   links inside a copy, change them back.
4. Commit only now, so that Git sees the same link as before.

Without the copy, an upgrade would leave the skills behind a link to another directory at
their old version. If other projects share that directory, they see the new skills too. In
local storage, Git hides skills only in `.agents/skills` and `.claude/skills`. If a link leads
to another directory of the repository, add that one to `.git/info/exclude` yourself.

These work beside a link without the steps: an upgrade that has no skill to write behind it,
`init` without `--with-skills`, `init --with-skills` if it has nothing to write, and all
commands that do not use skills, such as `validate`, `next`, and `start`.

A file in place of one of these directories stops the installation of skills too, and the
message names it. Git for Windows creates such a file for a link if `core.symlinks` is `false`.
Move the file away and run the command again. Before you commit, delete the directory that
the command created there and move the file back, or Git replaces the link for everyone.

## Applying is durable

A fully gated apply publishes the exact previewed candidate through one
recoverable transaction: the marker is fenced as layout 2 with a
`migration_fence` transaction id **before** any task, state, note, skill, or
`.gitignore` byte changes, the complete candidate — including the artifacts
ignore rule — publishes and post-validates, and the strict final marker
replaces the fence as the transaction's last operation.

A handled failure rolls every candidate-written byte back before the original
marker, `.gitignore` included, so an aborted upgrade never pairs a new ignore
rule with the pre-upgrade layout. An interruption leaves the fence plus the
retained transaction: every other command refuses (`recovery_pending` with the
transaction, or `migration_in_progress` when only the fenced marker remains),
and `taskrail recover <transaction-id>` derives the single safe restore,
accept, or clear action — accepting completes the layout 2 upgrade with the
ignore rule in place — see
[commands.md](commands.md#recovering-retained-transactions).

## Compatibility and downgrade

v0.4.0 refuses every command in a layout 2 repository. **v0.3.0 and older do
not: their commands still change the plan**, delete the loop policy of
tasks, and leave a `STATE.md` that `validate` rejects. Upgrade Taskrail
everywhere before you upgrade the repository. If an older version changed
the plan, restore the files from Git, and delete the task files that it
created.

Downgrade is complete Git reversion of the upgrade — never hand-editing the
marker. **Without Git, copy the project before the upgrade**, because nothing else
restores it.

If you worked with the new version after the upgrade:

1. Revert the upgrade commit. If `STATE.md` conflicts, take the reverted side with
   `git checkout --theirs planning/STATE.md`, add it, and continue the revert.
2. Run `taskrail repair --apply` with v0.4.0.

v0.4.0 does not know the new fields of a task. When it writes a task file, it removes the
loop policy and the completion and verification fields without a message. After another
upgrade, a loop therefore does not run these tasks until you allow them again.

An explicit `init --with-skills` request on a layout 1 repository is served by
the current layout, so skill installation keeps working independently of the
upgrade.
