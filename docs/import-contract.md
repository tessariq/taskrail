# Taskrail Import Contract (Draft Schema)

Status: shipped contract and schema. ImportDraft v1 remains the compatibility
format emitted by `--emit-prompt`; reviewed decomposition uses the separately
validated ImportDraft v2 publication flow.

T-033's structural import is the crude, no-LLM baseline: it mechanically parses
markdown structure into an `ImportDraft` (headings → spec sections; subheadings
and list items → task drafts) and prints it. It writes no file. The draft has no
`spec_ref`: you, or an agent (T-034), add one to each task before
`--apply <draft.json>` ingests the draft through `CreateTask`.

Spec reference: [`specs/v0.2.0.md#taskrail-import`](../specs/v0.2.0.md).

## Principle: No LLM Calls In The Binary

The Taskrail binary performs **no LLM calls**. The semantic lift — reading rough
human material and proposing structured tasks or spec sections — is the agent's
responsibility. Taskrail's job is to (1) hand the agent a prompt and the draft
schema via `--emit-prompt`, and (2) validate and ingest the agent's draft via
`--apply`. This keeps Taskrail provider-agnostic, consistent with the v0.1.0 LLM
exclusion.

## Sources And Targets

Import turns source material into Taskrail structure.

Source kinds (free-form markdown the agent reads):

- notes markdown files
- rough feature docs
- bug notes
- todo docs
- draft specs

The `--to` target selects what an applied draft produces:

| `--to`     | Produces                                              |
| ---------- | ---------------------------------------------------- |
| `tasks`    | task drafts ingested as `planning/tasks/` files      |
| `spec`     | spec section drafts for a `specs/` document          |
| `planning` | combined bootstrap: spec sections plus task drafts   |

## Flow

```
taskrail import notes.md --to tasks --emit-prompt   # binary emits prompt + schema
        -> agent reads source, returns an ImportDraft JSON document
taskrail import --apply draft.json                  # binary validates + ingests
taskrail validate                                   # checks the whole plan
```

**Run `validate` after every apply.** Apply checks the draft, not whether existing tasks
still fit a new version of their spec. If one refers to a heading that the new version
lacks, the plan is invalid, although apply prints `wrote spec` and exits 0
([how to fix it](commands.md#import-drafts)).

`--emit-prompt` is pure output: it produces the instructions and this schema for
the agent. `--apply` is the only write path; it parses the draft, runs the
structural validation below, then ingests each task draft through the existing
`CreateTask` path (T-027) so drafts and hand-created tasks share one validation
and scaffolding path rather than diverging.

## Draft Schema (Version 1)

The draft is a single versioned JSON object. The Go shape lives in
[`internal/taskrail/import.go`](../internal/taskrail/import.go) as `ImportDraft`;
`schema_version` is `importDraftSchemaVersion` and is bumped only on an
incompatible change.

```json
{
  "schema_version": 1,
  "target": "planning",
  "source": "notes.md",
  "tasks": [
    {
      "key": "auth",
      "title": "Add auth middleware",
      "spec_ref": "specs/v0.2.0.md#taskrail-import",
      "priority": "high",
      "dependencies": ["T-012-some-slug"],
      "body": "## Description\n\nWire up auth.\n"
    },
    {
      "key": "auth-tests",
      "title": "Cover auth middleware",
      "spec_ref": "specs/v0.2.0.md#taskrail-import",
      "dependencies": ["auth"]
    }
  ],
  "spec_sections": [
    { "heading": "Auth", "body": "Describe the auth surface." }
  ]
}
```

### Envelope fields

| Field            | Required | Notes                                          |
| ---------------- | -------- | ---------------------------------------------- |
| `schema_version` | yes      | must equal the current draft schema version    |
| `target`         | yes      | one of `tasks`, `spec`, `planning`             |
| `source`         | no       | originating source description, for provenance |
| `tasks`          | \*       | task drafts (see below)                         |
| `spec_sections`  | \*       | spec section drafts (see below)                 |

\* a draft must contain at least one task or one spec section.

### Task draft fields (map onto T-027 task fields)

| Field          | Required | Maps to / Notes                                              |
| -------------- | -------- | ----------------------------------------------------------- |
| `key`          | no       | draft-local handle for intra-draft dependencies; not persisted |
| `title`        | yes      | task `title`                                                 |
| `spec_ref`     | for apply\*\* | task `spec_ref`; `path#anchor` shape                   |
| `priority`     | no       | task `priority` (`high`/`medium`/`low`); defaults `medium`  |
| `dependencies` | no       | another draft `key` or the complete `id` of an existing task (see below) |
| `body`         | no       | legacy v1 input; accepted but ignored when tasks are applied |

\*\* A draft without `spec_ref` still parses, so that the structural import can print
one, but apply refuses a task without it. The reference is resolved at apply time, so a
`planning` draft can contain a spec section and a task that refers to it.

In the example, `auth` is a draft `key` and `T-012-some-slug` is an existing task.
Name an existing task by the complete `id` in its frontmatter. `T-012` does not
stand for `T-012-some-slug`, and apply refuses it. A task whose stored `id` is
just `T-012` is named `T-012`.

### Spec section draft fields

| Field     | Required | Notes                 |
| --------- | -------- | --------------------- |
| `heading` | yes      | section heading text  |
| `body`    | no       | section markdown body |

## Validation Rules

Validation is two-layered. **Draft-structural** rules (`ValidateImportDraft`)
never touch the filesystem so a draft can be checked before its target spec
exists. **Apply-time** rules reuse T-027's `CreateTask`, which performs the
filesystem-coupled checks once the spec and tasks are real.

Draft-structural (`ValidateImportDraft`):

- `schema_version` must equal the current version.
- `target` must be one of `tasks`, `spec`, `planning`.
- the draft must contain at least one task or spec section.
- task draft: `title` is required; `priority`, when set, must be valid;
  `spec_ref`, when set, must be a `path#anchor` shape (existence deferred);
  `dependencies` must each be a unique in-draft `key` or have the shape of a task
  id (existence deferred), and must not be the task's own `key`.
- task draft `key` values, when present, must be unique.
- spec section: `heading` is required.
- unknown JSON fields are rejected at parse time (`ParseImportDraft`).

Apply-time (reused from T-027 `CreateTask`):

- `spec_ref` file exists and the heading anchor is present.
- each dependency that is not an in-draft `key` equals the complete `id` of an
  existing task; a shortened id is refused.
- priority validity and id assignment.

Before these checks, apply refuses with `destination_exists` if the spec file that
`spec_sections` would create already exists. It never replaces a spec
([import the same source again](commands.md#import-drafts)).

V1 apply emits the same standard outcome-focused task scaffold as `task new`:
non-empty Description, Acceptance, and Verification Notes sections followed by
Implementation Notes. It does not publish the legacy `body` value and does not
claim the scaffold is semantically right-sized. Authors must split independently
useful outcomes, merge file/layer/phase fragments that establish only one result,
name required integration ownership, and use real dependencies and operator
gates. Task members cannot contain `loop_policy` or `loop_reason`; imported tasks
therefore remain implicitly held.

## Reviewed Decomposition (Version 2)

ImportDraft v2 is accepted only from an immutable, manifest-bound decomposition
publication with exact expected draft and manifest SHA-256 values. The same
operands without `--apply` preview the import
([commands](commands.md#reviewed-decompositions)). It is not the `--emit-prompt`
compatibility schema. Each reviewed task requires one exact body
containing exactly one non-empty `## Description`, `## Acceptance`, and
`## Verification Notes` section in that order. One optional
`## Implementation Notes` section may appear only last and may be empty. Other
H2s, duplicates, reordering, and a code fence that is never closed are rejected;
H3+ detail and closed fenced examples are allowed. Decoding and apply preserve
exact body bytes, including CRLF and whitespace. V2 task objects also forbid
loop-policy members and remain implicitly held.

The selected post-spec review subject must use its schema-2 declared-round
manifest. Schema-1 post-spec bundles remain readable as historical records, but
the decomposition boundary refuses them as new evidence.

The existing decomposition validators continue to own schema membership, real
spec anchors, dependencies, requirement trace coverage, review pass count,
fresh-context and exact-digest bindings, manifest dispositions, and source
freshness. Import continues to own transactional publication; body validation
does not replace those checks.

This split keeps one source of truth for the heavier checks: `--apply` does not
reimplement spec/dependency existence, it ingests through `CreateTask`.
