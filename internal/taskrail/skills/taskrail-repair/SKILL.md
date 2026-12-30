---
name: taskrail-repair
description: Conservatively repair mechanical Taskrail STATE.md drift through taskrail repair, never by hand-editing state
---

# taskrail-repair

Reconcile `planning/STATE.md` with the task files when they have drifted
mechanically — a `current_task` pointer that disagrees with the in_progress task, a
`status_summary` stale against a single in_progress task, an idle `status_summary`
or blocker `next_action` stale against the active-spec blockers, or stale
rendered task counts — without ever hand-editing authoritative state. The
`taskrail` binary proposes and applies only conservative, mechanical corrections;
it never advances a task status or invents work.

Requires the installed `taskrail` binary on `PATH`. Run it from the managed
repository's root.

## Source Checkout Guard

Before every command that can write tracked state, check whether the repository
is the Taskrail source checkout (it contains both `Taskfile.yml` and
`internal/toolchain/cmd/freshcheck`). If so, run `task taskrail:check`
immediately before the writer. This checks the exact `"${TASKRAIL:-taskrail}"`
binary the workflow will invoke. If it fails, stop, apply the remedy it names,
and rerun the guard; do not run the writer first. Installed adopter repositories
do not contain the source helper and skip this source-only guard.

## Flow

1. **Inspect.** Run `"${TASKRAIL:-taskrail}" validate --json` and read the violations. Repair
   only heals mechanical STATE.md drift; other violations (a missing `spec_ref`, a
   dependency cycle, more than one in_progress task) need human judgement. If state
   is ambiguous or non-mechanical, stop and report it before applying; do not
   choose a task or invent a correction.
2. **Dry-run.** Run `"${TASKRAIL:-taskrail}" repair --json`. This defaults to a dry run: it reports the
   proposed frontmatter corrections and the STATE.md body diff and writes nothing.
3. **Review.** Confirm every proposed change follows the task files (the source of
   truth) and only touches STATE.md. If a change would advance a status or
   fabricate work, stop — repair does not do that, so an unexpected proposal means
   the drift is not mechanical and needs manual investigation.
4. **Apply.** Run `"${TASKRAIL:-taskrail}" repair --apply --json` to write STATE.md and re-run
   validation.
5. **Re-validate.** Run `"${TASKRAIL:-taskrail}" validate --json` and confirm the state is valid. Any
   violation that remains was outside repair's mechanical scope; resolve it
   deliberately, never by editing STATE.md by hand.

## Conflicting STATE.md Across Parallel PRs

When several PRs are in flight, each regenerates `planning/STATE.md`, so branches
collide on it and a merge or rebase conflicts on the generated file. Never
hand-resolve those conflict markers — `STATE.md` is a projection of the task
files (the source of truth), so the conflict is sidestepped and the file is
regenerated, not merged:

1. **Take either side.** Resolve the `STATE.md` conflict by accepting one side
   whole (e.g. `git checkout --theirs -- <path>` or `--ours`, with the path that
   `git status` shows); the choice does not matter because the next step overwrites
   it. Never edit the conflict markers by hand.
2. **Re-project.** Follow the Flow above, including inspection, dry-run, review,
   the source-checkout guard before apply, and revalidation, to rebuild `STATE.md`
   from the merged task files. Distinct task-file edits can merge cleanly; confirm
   the merged task files are unambiguous before applying.
3. Commit the regenerated `STATE.md` with the merged task files after validation
   passes.

Boundary — repair only re-projects the derived aggregate. It does **not** resolve
a real conflict on the *same task file* (two PRs editing one task is genuine
content that a human resolves), and it still refuses ambiguous state it cannot
mechanically reconcile (e.g. more than one in_progress task). Resolve those
deliberately before re-projecting.

Optional at-the-source hardening — a repo may remove the collision entirely by
treating `STATE.md` as derived: configure a `merge=ours` merge driver on
the path of `STATE.md` (so git stops conflicting on it) and regenerate with
`repair --apply` after the merge. This is a repo-level choice and changes no
Taskrail CLI behaviour.

## Rules

- never hand-edit `planning/STATE.md` frontmatter or task status fields; route
  every correction through `"${TASKRAIL:-taskrail}" repair`
- treat `planning/STATE.md` as current state, never as a task/session log; repair
  never appends continuation prose
- never hand-resolve `STATE.md` merge-conflict markers; take either side, then
  `"${TASKRAIL:-taskrail}" repair --apply` re-projects it from the task files
- dry-run and review before `--apply`
- repair only reconciles mechanical drift; it never advances status or invents work
- inconsistencies repair leaves untouched are surfaced by validation — fix them
  through the tracked-work commands, not by editing state
- do not implement unrelated product changes during recovery-only runs
