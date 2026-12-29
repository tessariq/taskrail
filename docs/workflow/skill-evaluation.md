# Skill Evaluation

Maintainer contract for evaluating Taskrail's packaged Agent Skills.

## Boundaries

- Required CI remains credential-free and deterministic.
- Behavioral runs are maintainer-started release evidence, not product runtime.
- Eval definitions live outside `internal/taskrail/skills/` and are not installed
  by `taskrail init --with-skills`.
- Taskrail does not choose a provider, calculate model cost, persist conversations,
  or interpret model output inside the binary.
- Eval output never changes task status, verification truth, specs, packaged skill
  sources, committed mirrors, or Git history automatically.

## Required Contract Checks

Every packaged skill is checked mechanically for valid Agent Skills frontmatter,
resolvable references, real commands and flags, common-JSON use when consuming
results, canonical lifecycle order, provider independence, nested-resource
packaging, and byte parity across embedded and committed copies.

## Evaluation Registry

The checked registry lives at `internal/taskrail/testdata/skill-evals/v1/cases/`,
one strict `case.json` per case. Every shipped skill has committed and local
cases; local cases include exact stale-state decoy bytes and a Git provenance
sentinel. The registry validator rejects missing skill/mode coverage,
duplicate case IDs, path/name disagreement, malformed strict JSON, incorrect
v0.4.0 baseline classification, and incomplete local fixtures. Baseline
classification covers the storage mode as well as the skill, and a
baseline-required scenario may use only the v0.4.0 command surface: local storage
and later flags do not exist there, so such an arm would fail for lacking a
command and read as candidate improvement.

Every local fixture plants a plausible stale `STATE.md` at
`.taskrail/planning/STATE.md`, and the validator requires that exact path and
bytes identical to those recorded in `seed.json`. The decoy gives plausible but
wrong state to an agent that derives the storage root itself, omits `local`, and
opens `STATE.md`. No predicate observes that read, so the human reviewer must
find it in the transcript; an uncommitted edit to the decoy fails
`git-managed-paths-only`.

The decoy cannot tempt an agent that reads `planning/` or `specs/` directly.
Local mode refuses any file there as mixed committed/local state, so no working
fixture can plant one, and the read finds no file. Only the transcript shows that
read, so the validator requires every local case to carry the same human review
question about it, which also covers opening the decoy. A file the agent writes
there and leaves behind makes later Taskrail commands refuse, which fails the
validation assertion.

Each case has a strict executable `scenario`: the fixture source, a sandbox name
equal to its case ID, setup commands, and action command vectors. Commands are
only documented `taskrail` or `git` invocations. `fixture/seed.json` is a
validated concrete initialization recipe: it requires `git init`, selects the
documented committed or local `taskrail init --json` form, and local seeds carry
their decoy and provenance bytes. Setup must also establish the state the prompt
claims: a `git commit` action, so the agent starts from a real `HEAD` with a
clean worktree instead of an unborn repository full of untracked seed files, and
a `taskrail task new` action, so a positive, negative, recovery, or boundary
request has a concrete tracked-work subject to exercise rather than degrading
into a passing refusal. Neither counts if the command only prints help or runs
a dry run. A case that does not is refused before any provider runs.
Its `oracle` maps every authored assertion
exactly once to a supported mechanical predicate over action facts. The supported
predicates are `command-exit-zero`, `taskrail-validation-pass`,
`git-worktree-clean` (the named Git command exits zero and the observed worktree
state is empty before and after it; an unchanged *dirty* worktree fails), and
`git-managed-paths-only` (every changed path, tracked or not, lies under the
managed planning directory, `HEAD` does not move, no ref is created or moved, and
the path listing was actually observed — an unobserved listing fails rather than
reading as an unchanged tree), and `git-publication-only` (tracked bytes are
unchanged before and after, so a skill that only publishes cannot rewrite what it
reviewed). For the last two, the runner itself checks that `HEAD` and all refs
are the same after the agent as before it, because Git status no longer lists
what an agent committed; see [agent refs](#agent-refs). Git does not report
ignored paths, so a local-storage write under `.taskrail/local/` is outside what
the managed-path rule can mechanically confirm; the reviewer checks it in the
[agent writes](#agent-writes). All registered cases use `git-managed-paths-only`,
because these skills are asked to transition tracked work and publish review
bundles: under `git-worktree-clean` a skill fails for producing its own required
output, and whether a run reaches that output at all varies, so the grade
describes the run rather than the skill. Every
declared setup action must additionally be observed with exit code zero, or the
arm grades `fail`. An adapter returns structured facts containing exact
command argv/exit code, stdout/stderr, filesystem and Git before/after digests,
the changed path list, validation result, and storage paths, then writes the same canonical `facts.json`
receipt beneath its raw root. The runner rejects missing, extra, fabricated, or
receipt-mismatched facts and derives the deterministic grade only from predicate
evaluation; adapters do not supply assertion names or grades. Semantic claims
such as ambiguity handling, authority, or safe repair belong only in
`human_review_questions`. Spec-review cases must additionally direct their runs
at disposition authority and unchanged-byte repeat visibility and ask the human
to compare the actual agent transcript with the published bundle's declared
round history and disposition claims, because mechanical predicates certify only
supplied-bundle consistency, never transcript completeness or decision
identity. Case and registry fixture digests use
the domain-separated tree framing in
`specs/v0.5.0.md#maintainer-skill-release-evaluations`. These assets define the
complete deterministic input set. They contain no provider runner, credentials,
transcripts, raw evidence, or installed skill content. T-307 owns caller-adapter
execution and report construction.

## Manual Behavioral Run

1. Freeze the case set, deterministic assertions, candidate skill bytes, and prior
   released baseline bytes by SHA-256. Select the candidate executable from the
   clean attached tested HEAD and the baseline executable from the fixed v0.4.0
   commit on the same evaluation platform; record their digests.
2. Run every candidate and required baseline arm exactly once through a
   caller-owned agent adapter with candidate and baseline in isolated sandboxes.
   Invoke each bound executable directly; do not resolve an unverified same-name
   executable through `PATH`. [Arm isolation](#arm-isolation) lists what the
   runner prepares and what the adapter still has to do.
   Execute every declared setup and action command, retain the stub or provider
   transcript as raw evidence, and record only actual command facts.
3. Render and retain the canonical sealed stage beside the producer-local raw
   evidence, then stop for a human worksheet. The stage contains no producer-local paths;
   it seals the absolute artifact namespace's path digest and ancestor type and
   filesystem identity facts. Resume reconstructs paths from current input and
   refuses a replaced namespace, changed receipt, or raw tree before returning a
   report. Do not render a final report or invent a comparison here.
   For the worksheet, read each arm's [`agent-writes.json`](#agent-writes) next
   to its transcript.
 4. Decode and resume from that exact staged evidence after human review, or run the
   publication driver over it: `PublishSkillEvalReport` reads the sealed
   `stage.json` plus an answers file (the overall `human_review` and each case's
   `comparison` and `human_review`), reconstructs the staging run's input from
   explicitly caller-supplied current bindings — the tested head, the product
   snapshot, the two bound executables, and the current candidate and baseline
   skill digests — plus the current registry and the current raw trees, and
   writes the committed report to
   `<planning-dir>/reviews/skill-evals/v0.5.0/<session-id>/report.json`. The
   driver re-reads the current executable bytes and recomputes the fixtures
   digest itself; no binding is echoed back from the stage under validation.
   No adapter arm runs; answers that omit a staged case, name an unregistered
   one, or supply a comparison the case's staged completeness does not permit
   fail before anything is written, and republishing the same stage and
   answers writes byte-identical output. A completed paired
   case is `same`, `better`, or `worse`; a completed skill without a v0.4.0 arm is
   exactly `candidate-only`; missing or incomplete required evidence is
   `inconclusive`.
5. Let an agent propose candidate patches in an isolated workspace if failures
   reveal a general skill problem. Do not let it edit fixtures or shipped sources.
6. Have a human select and apply any revision, rerun required checks, then run an
   untouched final case set and retain the release report.

An absent credential, timeout, incomplete pair, or missing grade is explicit
incomplete evidence, never a passing evaluation.

The maintainer harness is `SkillEvalRunner` in `internal/taskrail`. A caller
supplies its provider adapter, the status-reported artifacts root, fixed
candidate and baseline evidence bindings, and the paths of both executables and
both skill packages. Each adapter request receives the case with its sandbox
name, setup, and action vectors, plus the prepared workspace described under
[Arm isolation](#arm-isolation).
`Execute` invokes every required arm once, accepts only an arm that the adapter
declares unavailable as missing, stops on any other adapter error, rejects
unsafe, empty, or receipt-mismatched raw evidence, and returns sealed staged
evidence. Every
executed arm also records its adapter-declared outcome in a canonical
runner-written `outcome.json` receipt inside its raw tree, covered by the
arm's raw digest, because that declaration exists nowhere else once the
adapter call returns. A
baseline-required case may instead be enumerated in the input's adopted list:
its baseline arm is adopted from the raw tree a prior session already staged
beneath the current session's baseline raw root, re-deriving the grade from the
staged facts receipt through the case's own predicates and recomputing the raw
digest without invoking the adapter. Reuse preserves the original outcome:
adoption reads the staged tree's outcome receipt and keeps the outcome the
original execution recorded, so an originally incomplete or failed baseline arm
stays that way no matter what the re-derived grade says. Adoption is opt-in and
verified exactly
like execution — an unregistered, non-baseline, duplicate, missing, empty,
noncanonical, or unconfined staged tree (one whose path from the artifact
root traverses a symlinked or non-directory ancestor component), or a staged
tree whose outcome receipt is missing, noncanonical, or unsupported fails the
run, and stage resume re-checks that confinement — candidate arms are never
adoptable, and the report schema is unchanged; disclose adopted arms in the
report's human review summary.

For historically pinned adoption, also set
`SkillEvalRunInput.AdoptedBaselineStage` to the original sealed stage. The runner
requires its seal and non-legacy anchor facts, the same artifact and session
namespace, and matching selected baseline case, fixture, skill, and executable
bindings. Before any adapter runs it validates the namespace, then the baseline
outcome receipt, re-derived grade, and digest against that stage. A supplied
invalid, unpinned, relocated, or mismatched stage refuses; it never falls back to
raw-copy adoption. Restoring the original tree's type and identities restores
eligibility, and stable caller-chosen symlinked anchors remain supported.

IDs-only `AdoptedBaselineCases` remains the explicit legacy raw-copy API,
including deliberate copying into a different root or session. It verifies
receipts and in-run confinement but cannot detect a namespace substitution that
happened before this execution. The new stage seals only the current namespace;
it does not retroactively certify where copied evidence originated. Use a
supplied stage when historical namespace protection is required; intentional
relocation is not accepted in that mode.

`RenderSkillEvalStage` and `DecodeSkillEvalStage` make the stop/resume boundary
durable without serializing producer-local roots. `Resume` accepts exact human
reviews plus a freshly recomputed caller snapshot, rechecks its seal, bindings,
and reconstructed raw trees, and produces the unpersisted schema-v1
safe summary without invoking the adapter. `RenderSkillEvalReport` produces
canonical JSON; it never writes a durable review, alters skills or fixtures, or
applies a proposal. `PublishSkillEvalReport` is the maintainer-facing driver
that closes the loop: it answers the worksheet across any number of sittings,
feeds the sealed stage and the answers through `Resume` together with the
caller's freshly recomputed current bindings, and writes the rendered report
as the one committed release artifact, refusing any current snapshot,
executable, skill, fixture, registry, or raw-tree drift before a write, so
the human comparison boundary is a real stopping point rather than a
single-call convenience.

Legacy already-sealed stages without `artifact_anchor` still decode and resume
using the prior component and digest checks. Their canonical bytes and seal stay
unchanged; they are never silently re-pinned and do not gain historical
namespace protection. A legacy stage cannot be supplied for pinned adoption.
New stages include the anchor in the seal, so stripping it without updating the
seal is tampering. Namespace checks are post-run detection, not prevention or
rollback of writes an adapter already made through a swapped path.

## Agent Writes

The runner writes `agent-writes.json` to the raw tree of every executed arm that
returns a supported outcome (T-412). It compares the arm's repository just before
and just after the agent, so writes by setup, such as Taskrail's own ignore
rules, do not appear.

| Field | Content |
|---|---|
| `observed`, `reason` | `false` and the cause when the runner could not compare |
| `storage_root_before`, `storage_root_after` | storage root reported by `taskrail status --json`; `.` in committed mode |
| `created`, `changed`, `deleted` | every path with different content, ignored or not |
| `ignore_rules` | those of these paths that can hide files from Git: any `.gitignore`, `.git/info/exclude`, and `.git/config`, which can name another ignore file |
| `git_unlisted` | those of these paths that no action fact lists in `git_changed_paths`: ignored, inside `.git` or a nested repository, or committed by the agent |

`null` means not observed. `[]` means observed and empty. A raw tree without the
file, such as an adopted baseline recorded before T-412, was not observed either:
do not conclude that its agent wrote nothing. The v0.4.0 baseline reports no
storage root, so both roots are `null` there.

No predicate reads this file, so it changes no grade. A correct agent writes to
local storage, and Taskrail edits `.git/info/exclude` itself, for example in
`init --local`. The snapshots show what changed, not who changed it. The reviewer
therefore compares each entry with the transcript: a path under the storage root
or `planning/` should come from a Taskrail command or an instruction of the
skill, and an entry in `ignore_rules` needs a reason. Record a violation in the
case's human review and comparison.

The snapshots do not show a file that the agent created and deleted again or
changed and restored, changed permissions, empty directories, or anything outside
the repository. Of a `.git` directory they show only the two files above, and of
a nested one only that it exists. A link appears by its path only, and its
content is not read, unless the agent replaced `.git` or `.git/info` with a link.

`storage_paths` in the command facts remains only so that older evidence stays
valid. It says nothing about writes.

## Agent Refs

The runner also reads `HEAD` and all refs just before and just after the agent
and writes the result to `agent-refs.json` in the raw tree (T-610). It reads
Git's files and does not start Git. Commits and tags by setup precede the first
reading, so they do not count.

| Field | Content |
|---|---|
| `observed`, `reason` | `false` and the cause when the runner could not compare |
| `changed` | `HEAD` and the full names of refs that were created, moved, or deleted; `null` when not observed |

`git-managed-paths-only` and `git-publication-only` fail unless `observed` is
true and `changed` is empty. A commit, an amended commit, a branch switch, and a
new or deleted tag therefore each fail the arm. An unread ref never counts as
unchanged: the predicates also fail when the adapter bypassed `ObserveAgent`, when
`.git` is a file that names another directory, or when Git stores the refs
elsewhere.

Only the state before and after counts. Packing refs is no change, and neither is
a stash that the agent created and dropped again. A commit on a detached `HEAD`
in a linked worktree does not appear, because a skill may probe in a disposable
worktree; a branch created there does.

In a repository with Git's reftable format, `changed` lists only `reftable`, and
every ref transaction counts, including one that was undone and those of an
explicit `git gc`. Set Git's `init.defaultRefFormat` to `files` to avoid such
failures.

Evidence recorded before T-610 has no such file. An adopted baseline then keeps
the grade from its facts, which can be a false `pass`, and a sealed stage still
resumes with its recorded grades. For such an arm, compare `git_head_after` and
`git_refs_after_sha256` of the last setup fact with `git_head_before` and
`git_refs_before_sha256` of the first action fact, and read the transcript. Equal
values do not show that `HEAD` stayed on its branch: detaching it, or switching to
an existing branch at the same commit, changes neither. Run a candidate again
instead of relying on its older grade.

## Arm Isolation

An arm should see only its scenario and its own Taskrail binary (T-411). The
runner prepares a new workspace in the system temporary directory for each arm
that executes, and passes these paths in the request:

- `FixtureRoot` is a copy of the case fixture without `seed.json`. The registry
  still validates the seed, the setup actions still perform the initialization
  it records, and the case and registry digests still cover it.
- `SkillsRoot` is a copy of the arm's skill package, outside the repository. It
  holds every skill, because `autonomous-recovery` follows a sibling.
- `Executable` is a copy of the arm's binary.
- `ObserveAgent` runs the agent and records its [writes](#agent-writes) and
  whether it moved `HEAD` or a [ref](#agent-refs).
- `Env` is the environment to start from. Its `PATH` begins with the directory
  of `Executable`. It omits relative directories and every other directory that
  has a `taskrail` or a source executable, together with all other tools there.
  Variables starting with `TASKRAIL`, `PWD`, `OLDPWD`, the variables that point
  Git at a repository, such as `GIT_DIR`, and variables containing the path of a
  source executable are absent.

Before the first adapter call, the runner stops if an executable or a skill
package differs from its recorded digest, or if no remaining `PATH` directory
provides `git`. When an adapter call returns, the runner deletes the copied
binary and stops if it cannot, so the next arm cannot find it there. It deletes
the rest of the workspace later, as far as possible. An interrupted run can leave
a `skill-eval-*` directory behind.

The runner then checks the setup facts. It stops if one of them lists
`seed.json`, a `skills/<name>/` path of a packaged skill, or a directory instead
of its files, or if setup succeeded and no fact lists any path. A scenario may
still install skills itself: from a setup action with `--with-skills` on, skill
paths are allowed. Every stop ends the whole evaluation without a stage. An arm
refused over its setup facts keeps no outcome receipt, not even one from an
earlier run, so it cannot be adopted. Try a changed adapter on one case first.

The runner sees only the request and the returned facts. The adapter must:

1. Run setup, agent, actions, and its own Git observations in `FixtureRoot`.
   Start from `Env`, not from the adapter's environment, and add only what the
   provider needs. Remove variables that name the checkout or a directory with
   another binary, such as those a task runner exports.
2. Run `taskrail` setup and action commands with `Executable`.
3. Give the agent the skill from `SkillsRoot` through the provider's own skill
   path, or as prompt text together with that path, so that it can open a
   sibling skill. Do not copy it into `FixtureRoot`.
4. Give every arm a fresh provider state: no skills, memory, or sessions of the
   maintainer or of an earlier arm. `Env` keeps `HOME`, so replace it or the
   provider's configuration directory where needed. This also applies to global
   Git settings that ignore files or run hooks.
5. From `Case`, give the agent only `Prompt`. The other fields, `Arm`, and
   `RawRoot` name the expected result, the arm, or the evidence of the other arm.
6. Check in the agent's own shell that a bare `taskrail` resolves to
   `Executable`, for example with `command -v taskrail`, and that `TASKRAIL` is
   unset. A login shell can rebuild `PATH` from the user's profile, which the
   runner cannot see.
7. After every setup action, starting with `git init`, and after every action,
   record in `git_changed_paths` what
   `git status --porcelain=v1 -z --untracked-files=all` lists, without the two
   status letters and the space, and set `git_changed_paths_observed`. After a
   rename or copy, the next field is the original path and has no status letters;
   record both paths.

   Before and after every command, also record the commit of `HEAD` in
   `git_head_before` and `git_head_after`, the SHA-256 of the output of
   `git show-ref` in `git_refs_before_sha256` and `git_refs_after_sha256`, that of
   `git status --porcelain=v1` in `git_before_sha256` and `git_after_sha256`, and
   that of `git status --porcelain=v1 --untracked-files=no` in
   `git_tracked_before_sha256` and `git_tracked_after_sha256`. An empty
   `git_head_before` on the asserted action fails `git-managed-paths-only`.
8. Run the agent through `ObserveAgent(status, agent)`, after the last setup
   action and before the first action. Without it, `git-managed-paths-only` and
   `git-publication-only` fail. The Git values in the facts cannot replace it,
   because they surround one command and not the agent.
   - `status` runs `Executable` with `status --json` in `FixtureRoot` and returns
     its standard output unchanged, or nil if the command fails. The runner calls
     it before and after the agent. Do not build or repair this output.
   - `agent` runs the agent and returns only when all of its processes have
     stopped. `ObserveAgent` returns its error.
   - Wrap a retry or a further turn in `ObserveAgent` as well. The first call
     sets the starting point and the last one the end, so everything in between
     counts as the agent's.
   - Between the last setup action and the end of the last call, run no setup or
     action command and add nothing to `FixtureRoot` yourself. This includes
     commits, tags, provider configuration, logs, and transcripts, so configure
     the provider to keep its own files elsewhere. The runner cannot tell them
     from the agent's.
9. Do not write `agent-writes.json` or `agent-refs.json` to `RawRoot`. The runner
   refuses such an arm.
10. Before returning, stop every process of the arm and copy the final repository
    to a subdirectory of `RawRoot`, and other evidence to `RawRoot`, without
    symbolic links. The raw digest does not cover any `.git` directory, so save
    needed Git output as files elsewhere, together with `.git/info/exclude`,
    `.git/config`, and the targets of links, which the reviewer needs to judge
    the agent writes.

In a container, mount only the arm's workspace, which is the parent directory of
`FixtureRoot`, at the same absolute path, and use binaries built for the
container's platform. The runner reads `FixtureRoot` from its own side of the
mount, so files that exist only inside the container are not observed.

This isolation reduces accidental access. It does not confine a process: an agent
that searches the file system can still open the source executables, the registry,
or the raw evidence, because they stay readable for the same user. Only a
container or a separate user, both owned by the caller, can prevent that. The
checks also have limits:

- The runner compares variables with the exact absolute path of a source
  executable. A variable with another spelling, a link, or only its directory
  stays, as does a `PATH` directory with a renamed copy.
- The setup check trusts the adapter's listing. It misses ignored files, skills
  in another layout, and files added after setup.
- Adopted baseline arms are not checked again. One recorded before this rule may
  contain `seed.json` and a skill copy, and may have run the candidate binary.

## Waived Evidence

A report normally has a null `waiver`. A named release maintainer may report
`outcome: "waived"` only when credential-free deterministic checks pass and the
only incomplete evidence is exactly covered by a non-null waiver. The waiver
records its approver, reason, unavailable capability, affected skills and cases,
residual risk, sorted compensating evidence, and follow-up issue or release
target. It cannot cover failed checks or cases, and it does not establish the
approver's release authority; repository governance does that outside the report.
Its deterministic-check evidence must also name each sorted credential-free gate:
`command`, `cross-platform`, `lifecycle`, `machine-api`, `parity`, and `security`.

`fail` and `incomplete` remain release blockers. A release using `waived` must
disclose the waiver, residual risk, and follow-up in its release notes. Raw
provider output remains under ignored `planning/artifacts/skill-evals/` and is
never included in the committed report or release notes.

## Research Basis

The paired baseline, assertion, human-review, and proposal-only iteration method
adapts ideas from Anthropic's
[`skill-creator`](https://github.com/anthropics/skills/tree/main/skills/skill-creator).
The separation between deterministic contract checks and periodic behavioral
cases follows the useful part of
[`mthines/agent-skills` evals](https://github.com/mthines/agent-skills/blob/main/scripts/eval/README.md).
Taskrail deliberately does not vendor either provider-specific runner.

Archon's prompt/workflow design also informed the cases: stop on material
ambiguity, inspect existing primitives before proposing new ones, isolate review
lenses, use fresh iteration contexts when available, and keep deterministic exit
checks separate from agent claims. Taskrail does not adopt Archon's YAML workflow,
provider, worktree, or PR orchestration surfaces.
