---
id: T-538-check-ignored-artifacts-with-git
title: Report artifacts as ignored only when Git ignores them
status: todo
priority: low
spec_ref: specs/v0.5.0.md#local-planning-mode
dependencies: []
updated_at: "2026-12-26T20:36:32Z"
---

# T-538-check-ignored-artifacts-with-git Report artifacts as ignored only when Git ignores them

## Description

Bug, reproduced on Linux with Git 2.55 while working on T-509; older than that task.
`init`, `retrofit`, the layout 2 upgrade, and `local promote` read the root
`.gitignore` themselves and report it as preserved in two cases where Git does not
ignore the artifacts:

- `.gitignore` is a symbolic link whose target has the rule. Since version 2.32, Git
  does not follow such a link, so none of its rules apply. When the target lacks the
  rule, the commands refuse and advise adding it by hand, which does not help either.
- A later, broader rule such as `!artifacts/` or `!*/` includes the directory again.

This can happen in normal use, for example with a dotfiles manager, but is rare. It is
a false success: `verify` then leaves untracked evidence that `git add -A` commits, and
`prompt render ... --review` refuses. No bytes are lost.

Related: with a hard-linked `.gitignore` that lacks the rule, the layout 2 upgrade
preview succeeds and its apply refuses. `local promote` refuses in both.

Outcome: a command reports the artifacts as covered only when Git ignores them, or when
the user excluded them from the rule on purpose.

## Acceptance

- With a linked `.gitignore`, each command either makes Git ignore the artifacts or refuses before the first write, and the advice in the message works.
- With a later broad negation, the artifacts are ignored afterwards, or the command names the rule that prevents it.
- An exact negation such as `!/planning/artifacts/`, and a rule narrowed or commented out in Taskrail's block, still count as a deliberate choice.
- The preview of the layout 2 upgrade and its apply agree about a hard-linked `.gitignore`.

## Verification Notes

- Real CLI: run each command over each kind of `.gitignore` and compare the result with `git check-ignore`.

## Implementation Notes
