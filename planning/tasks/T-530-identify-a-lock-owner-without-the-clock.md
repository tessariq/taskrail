---
id: T-530-identify-a-lock-owner-without-the-clock
title: Identify a lock owner without the clock
status: todo
priority: low
spec_ref: specs/v0.5.0.md#repository-discovery-locking-and-recovery
dependencies:
    - T-527-get-past-a-reused-lock-pid
updated_at: "2026-12-26T15:03:12Z"
---

# T-530-identify-a-lock-owner-without-the-clock Identify a lock owner without the clock

## Description

T-527 gets past a reused PID with two proofs together: a free kernel lock, and a
process that is a zombie or started after the lock. On Linux the start time comes from
the current clock, and an ordinary record does not say whether its owner could hold it.
Two effects remain on Linux:

- A live owner looks gone when `lock clear` runs through another mount than the owner,
  such as the directory below a FUSE or overlay mount, and the clock was also set
  forward since the lock was taken. Then two writers can run at once. Reproduced with a
  backdated `started_at`, not with a real clock change.
- A dead ordinary writer still needs the manual step of `lock status` on NFS, SMB, FUSE,
  and other filesystems that `holdsAreVisible` does not list, and after the clock was
  set back.

The boot ID and the start ticks of the owner identify it exactly, without the clock.
They need a new field in the lock record and a spec change, so a maintainer has to
approve both first. No release has written lock records yet, so before v0.5.0 the field
needs no compatibility rule.

Outcome: on Linux, whether a PID still belongs to the lock's owner does not depend on
the clock or the filesystem.

## Acceptance

- A live owner refuses with `lock_held` after any clock change, through every mount of the repository.
- An owner whose PID was reused clears on every filesystem, also after the clock was set back.
- A record without the new identity, and one from another PID namespace, is judged as today.

## Verification Notes

- Process test in `internal/repolock`: change only the recorded start identity, with a start time that says the opposite.
- Manual on Linux: a live writer on a bindfs mount, cleared through the directory below it.

## Implementation Notes
