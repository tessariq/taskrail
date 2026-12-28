---
id: T-603-correct-small-setup-results
title: Correct small wrong results of setup commands
status: todo
priority: low
spec_ref: specs/v0.5.0.md#layout-compatibility-and-upgrade
dependencies: []
updated_at: "2026-12-28T17:58:42Z"
---

# T-603-correct-small-setup-results Correct small wrong results of setup commands

## Description

Found at 2208663 by the acceptance check with the real CLI. Small wrong results of setup
commands. None of them loses work:

- An unmarked project in use lost `specs/v0.1.0.md`: `init` refuses, but `retrofit --apply` writes a starter spec.
- `init` previews cleanly beside a linked `specs/v0.1.0.md` or a lone `specs/readme.md`, but `--apply` refuses.
- After a manual change of `specs_dir`, `init` advises a `spec activate` that refuses.
- `init` adopts a plan with a damaged task and reports `validation: null`.
- An own `specs/V0.1.0.md` gives exit 0 with `validation: invalid`; a `Specs/` directory is refused without a step.
- Local skill commands refuse with `is not safe to create` or `is not safe to refresh`, without a step. With a linked skill directory that already holds packaged skills, that comes only after the user has followed the steps for the link.
- `init --with-skills --force` on layout 1 backs up skills that were not edited. T-591 names this too.
- With only starter files and no `STATE.md`, `status` advises `init --local`, which refuses. The other advised command, `init`, works.

Outcome: setup previews, refusals, and advice agree with what the commands do.

## Acceptance

- Each case above gives a result that matches its preview and a step that works, or the documentation states the limit.

## Verification Notes

- Repeat each case with the real CLI, with `--json` where the command has it.

## Implementation Notes
