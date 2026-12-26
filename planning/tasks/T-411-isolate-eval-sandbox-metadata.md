---
id: T-411-isolate-eval-sandbox-metadata
title: Keep harness metadata and the candidate binary out of eval sandboxes
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#maintainer-skill-release-evaluations
dependencies: []
updated_at: "2026-12-25T23:59:21Z"
completion_id: "ac1014d6928eb03e2bb6d2baaef842d1"
last_verification_id: "1db6f098c2ecf9b3be87e83b039c49cb"
last_verification_result: pass
last_verified_at: "2026-12-25T23:59:21Z"
last_verified_completion_id: "ac1014d6928eb03e2bb6d2baaef842d1"
---

# T-411-isolate-eval-sandbox-metadata Keep harness metadata and the candidate binary out of eval sandboxes

## Description

Eval sandboxes commit harness metadata (`seed.json`, which names the decoy, and
the `.agents/skills` copy) into the evaluated repository. Several agents read
`seed.json`, and the `taskrail-import-committed` baseline used it as its import
source. Inside baseline arms a bare `taskrail` resolves to the working-tree
v0.5.0 build; this run only reached a read-only `--help`, but a baseline writer
could contaminate an arm. `TASKRAIL` also exposes an absolute path outside the
sandbox.

That committed `.agents/skills` copy is also what produced T-400's sighting: the
local fixture seeds run `init --local --json` with no `--with-skills`, so nothing
in the registry creates a skill copy, yet `taskrail-decompose-local` and
`taskrail-repair-local` both saw `local status` report
`local_exclusion_invalid` over `.agents/skills/<skill>`. The harness commits the
copy, which makes it tracked, and a tracked path can never be effectively
excluded. So that arm observed a sandbox artifact, not its scenario. T-400 owns
the product-side contract, reproduced independently of any fixture; this task
owns keeping the copy out of the sandbox.

Outcome: an arm sees only its scenario and cannot reach the other arm's binary.

## Acceptance

- Seed metadata is consumed by the harness and absent from the agent-visible
  repository.
- Within an arm, bare `taskrail` resolves to that arm's binary or is absent.
- Registry and raw-evidence digest rules still hold.

## Verification Notes

- Runner or adapter tests; the release adapter itself is caller-owned.

## Implementation Notes

- 2026-12-25T23:59:20Z: The skill-evaluation runner prepares one workspace per executed arm: the fixture without seed.json, the skill package beside the repository, and a copy of the arm's binary as the only taskrail on the supplied PATH. It checks binaries and skills against their recorded digests before the first adapter call and stops when setup facts list harness files. docs/workflow/skill-evaluation.md lists the adapter's remaining duties and the limits.
- 2026-12-25T23:59:21Z: verification pass id 1db6f098c2ecf9b3be87e83b039c49cb previous none completion ac1014d6928eb03e2bb6d2baaef842d1
