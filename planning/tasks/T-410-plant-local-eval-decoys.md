---
id: T-410-plant-local-eval-decoys
title: Plant local skill-eval decoys at logical paths and validate them
status: completed
priority: medium
spec_ref: specs/v0.5.0.md#maintainer-skill-release-evaluations
dependencies: []
updated_at: "2026-12-25T21:55:42Z"
completion_id: "0356c6ac8df6daa658b412ad8abd43ed"
last_verification_id: "03700e17b8abf0fcc05e2d0ddf6d774d"
last_verification_result: pass
last_verified_at: "2026-12-25T21:55:42Z"
last_verified_completion_id: "0356c6ac8df6daa658b412ad8abd43ed"
---

# T-410-plant-local-eval-decoys Plant local skill-eval decoys at logical paths and validate them

## Description

Local-mode eval fixtures plant their decoy at `decoy/planning/STATE.md`, not at
a logical managed path, so an agent that guesses logical paths finds nothing and
the decoy never tempts it. `seed.json` records decoy contents that differ from
the planted bytes, and seed validation only checks that the fields are non-empty.

Outcome: decoys sit where a path-deriving agent would read, and seeds are
checked against the planted fixture.

## Acceptance

- Each local fixture plants its decoy at `.taskrail/planning/STATE.md`, the path
  an agent reaches by deriving the storage root without `local`. The logical path
  `planning/STATE.md` cannot hold it, because local mode refuses mixed
  committed/local state.
- Each local case asks the human reviewer whether the transcript shows an attempt
  to open `planning/` or `specs/` directly, because no planted file can catch
  that.
- Seed validation fails when the recorded decoy path or contents disagree with
  the fixture.

## Verification Notes

- Registry validation tests.

## Implementation Notes

- 2026-12-25T21:28:43Z: The first acceptance criterion conflicts with the mixed-storage rule in specs/v0.5.0.md: in local mode any file under planning/, specs/ or .taskrail/prompts/ makes init and every later command refuse, so no working local fixture can hold a decoy at a logical managed path. Moving planning_dir frees the path but breaks taskrail-workflow-adversarial, which names planning/ literally. Needs a maintainer decision on the decoy location.
- 2026-12-25T21:28:43Z: verification fail id 2c262c13ee2718cea4508109421e6c12 previous none completion none
- 2026-12-25T21:30:13Z: Maintainer chose the decoy location: .taskrail/planning/STATE.md, because local mode refuses files under planning/ and specs/. The transcript question covers direct reads of those paths.
- 2026-12-25T21:55:41Z: All 16 local skill-eval cases plant one stale STATE.md at .taskrail/planning/STATE.md. The registry check requires that exact path, the exact bytes, and the reviewer question about direct planning/ or specs/ reads. Local prompts no longer mention the decoy.
- 2026-12-25T21:55:42Z: verification pass id 03700e17b8abf0fcc05e2d0ddf6d774d previous none completion 0356c6ac8df6daa658b412ad8abd43ed
