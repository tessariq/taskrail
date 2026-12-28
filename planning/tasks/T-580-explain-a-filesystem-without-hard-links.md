---
id: T-580-explain-a-filesystem-without-hard-links
title: Explain a filesystem without hard links
status: todo
priority: low
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies: []
updated_at: "2026-12-28T00:39:03Z"
---

# T-580-explain-a-filesystem-without-hard-links Explain a filesystem without hard links

## Description

On a filesystem without hard links, `init --local` and `local promote --apply` exit 1 with
`durable transaction recovery_pending at prepared: linkat ...: operation not permitted`.
Nothing is lost and nothing is pending: the command leaves no file, lock or change. But the
message names neither the cause nor a step, and "recovery_pending" sends the user to a
recovery that does not exist.

Durable transactions publish every file with a hard link and have no other path. Ordinary
writers and the lock do have one.

Outcome: a user on such a filesystem learns why the command cannot run there and what to do,
or the command works there.

## Acceptance

- When the filesystem refuses hard links, `init --local`, a local skill refresh,
  `local promote --apply` and the layout 2 upgrade either succeed or refuse with a message
  that names hard links as the cause and gives a step that works.
- A refusal does not say that a recovery is pending when none is, and it leaves every file as
  it was.
- If a publication path without hard links is added, a kill at any of its steps is
  recoverable and it never replaces a file that appeared in the meantime.
- Behavior on filesystems with hard links does not change.

## Verification Notes

- Refusal: make link calls fail, for example with `strace -f -e trace=linkat
  -e inject=linkat:error=EPERM`, run each command, and compare the tree before and after. A
  test that injects the link error at the durable filesystem layer is enough for the suite.
- Added path, if any: stop the process after each step, recover, and run the command again.

## Implementation Notes
