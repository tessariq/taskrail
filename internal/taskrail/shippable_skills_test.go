package taskrail

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// shippableSkillsDir holds the repo-agnostic skill set embedded and installed by
// `taskrail init --with-skills` (T-030), resolved relative to this package. Since
// T-055 it is the single skill source: the bespoke repo-root skills/ tree was
// retired and this repository adopts the packaged set like any adopter.
const shippableSkillsDir = "skills"

// taskAuthoringSkills create tracked tasks via `taskrail task new`. taskrail-import
// and taskrail-retrofit are excluded: they author tasks through
// `taskrail import --apply`, covered by TestImportSkillInvokesImportCommand and
// TestRetrofitSkillDrivesGuidedFlow.
var taskAuthoringSkills = []string{
	"autonomous-backlog",
	"autonomous-task",
	"autonomous-verify",
	"taskrail-spec",
}

// dogfoodingOnlySkills lists skills that must never leak into the shippable set.
// It is currently empty: autonomous-recovery graduated in T-054 once the widened
// repair surface removed its need to bypass the CLI, and autonomous-manual-test
// in T-081 (its manual-test artifacts stay ephemeral and gitignored rather than
// becoming a product invariant, so shipping the skill needs no new invariant).
// The guard stays so a future dogfooding-only skill re-arms it without new wiring.
var dogfoodingOnlySkills = []string{}

func shippableSkillPath(name string) string {
	return filepath.Join(shippableSkillsDir, name, "SKILL.md")
}

func readShippableSkill(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(shippableSkillPath(name))
	if err != nil {
		t.Fatalf("read shippable skill %s: %v", name, err)
	}
	return string(data)
}

// assertSkillReferences fails if the skill body omits any of the wanted
// substrings, keeping per-skill command-flow assertions to one call site.
func assertSkillReferences(t *testing.T, name string, wants ...string) {
	t.Helper()
	body := strings.Join(strings.Fields(readShippableSkill(t, name)), " ")
	for _, want := range wants {
		want = strings.Join(strings.Fields(want), " ")
		if !strings.Contains(body, want) {
			t.Errorf("%s skill must reference %q", name, want)
		}
	}
}

func TestShippableSkillsExist(t *testing.T) {
	for _, name := range shippableSkills {
		if got := readShippableSkill(t, name); strings.TrimSpace(got) == "" {
			t.Errorf("shippable skill %s is empty", name)
		}
	}
}

// The whole point of the shippable set: it invokes the installed binary, never
// `go run ./cmd/taskrail`, which only resolves inside this source tree.
func TestShippableSkillsNeverUseGoRun(t *testing.T) {
	for _, name := range shippableSkills {
		if strings.Contains(readShippableSkill(t, name), "go run") {
			t.Errorf("shippable skill %s must not reference 'go run'", name)
		}
	}
}

// skillEntryPoint is the only form in which a packaged skill may name the
// configurable binary (T-051). A loop sets TASKRAIL to a path inside the project,
// which a shell splits at a space without the quotes (T-641). Checks that forbid
// a command build on this constant, so that they cannot silently match nothing.
const skillEntryPoint = `"${TASKRAIL:-taskrail}"`

// Shippable skills invoke the binary through skillEntryPoint and never hardcode
// a `taskrail <cmd>` prefix, which would defeat the override and, in this repo,
// silently resolve a stale installed binary. Prose references to the `taskrail`
// binary (no trailing subcommand) are fine.
func TestShippableSkillsUseConfigurableEntryPoint(t *testing.T) {
	for _, name := range shippableSkills {
		if !strings.Contains(readShippableSkill(t, name), skillEntryPoint) {
			t.Errorf("shippable skill %s must invoke the binary via %s", name, skillEntryPoint)
		}
	}
	// An invocation opens a code span or starts a line of a code block. \s (not a
	// literal space) also catches one that word-wraps immediately after `taskrail`.
	// It is what distinguishes an invocation from a bare `taskrail` prose
	// reference, whose closing backtick abuts the name.
	hardcoded := regexp.MustCompile("(?m)(?:`|^[ \t]*)taskrail\\s.*")
	otherForm := regexp.MustCompile(`.*\$\{?TASKRAIL\b.*`)
	for path, content := range embeddedSkillFiles(t) {
		rest := strings.ReplaceAll(content, skillEntryPoint, "")
		for _, line := range append(hardcoded.FindAllString(rest, -1), otherForm.FindAllString(rest, -1)...) {
			t.Errorf("%s must invoke the binary only as %s: %q", path, skillEntryPoint, line)
		}
	}
}

var defaultPlanningDirCommand = regexp.MustCompile("`(" + regexp.QuoteMeta(skillEntryPoint) + "|git) [^`]* planning/[^`]*`")

func TestShippableSkillsHaveStorageNeutralInventory(t *testing.T) {
	// Each entry names the observed command or instruction that proves either
	// storage-independent behavior or an explicitly mode-specific boundary.
	inventory := map[string]struct {
		storageIndependent []string
		modeSpecific       []string
	}{
		"autonomous-backlog":            {[]string{"task show <task-id> --json", "spec show <version> --json"}, []string{"status --json", "committed mode", "local mode"}},
		"autonomous-task":               {[]string{"task show <task-id> --json", "spec show <version> --json"}, []string{"status --json", "committed mode", "local mode"}},
		"autonomous-verify":             {[]string{"task show <task-id> --json"}, []string{"status --json", "storage.artifacts_dir"}},
		"autonomous-recovery":           {[]string{"../taskrail-repair/SKILL.md"}, nil},
		"autonomous-manual-test":        {[]string{"task show <task-id> --json"}, []string{"status --json", "storage.artifacts_dir"}},
		"taskrail-loop":                 {[]string{"loop --dry-run --json"}, nil},
		"taskrail-import":               {[]string{"import --apply draft.json --json"}, nil},
		"taskrail-retrofit":             {[]string{"retrofit <notes.md> --apply --json"}, nil},
		"taskrail-repair":               {[]string{"repair --apply --json"}, nil},
		"taskrail-spec":                 {[]string{"spec show <version> --anchors --json"}, nil},
		"taskrail-spec-review":          {[]string{"spec show <version> --json"}, []string{"status --json", "storage.artifacts_dir"}},
		"taskrail-decompose":            {[]string{"review show <post-spec-manifest> --json", "spec show <version> --json"}, []string{"status --json", "storage.artifacts_dir"}},
		"taskrail-sdd-handoff":          {[]string{"spec show <version> --anchors --json"}, nil},
		"taskrail-gap":                  {[]string{"spec show <version> --json", "task show <task-id> --json"}, nil},
		"taskrail-task-review":          {[]string{"task show <task-id> --json", "spec show <version> --json"}, []string{"status --json", "artifacts root"}},
		"taskrail-workflow-adversarial": {[]string{"review show <memory> --json", "task show <task-id> --json", "--expect-product-sha256 <digest> --json"}, []string{"status --json", "artifacts_dir", "both committed and local storage modes"}},
	}

	if len(inventory) != len(shippableSkills) {
		t.Fatalf("storage-neutral inventory has %d skills, want %d", len(inventory), len(shippableSkills))
	}
	for _, name := range shippableSkills {
		entry, ok := inventory[name]
		if !ok {
			t.Errorf("storage-neutral inventory is missing %q", name)
			continue
		}
		body := readShippableSkill(t, name)
		if strings.Contains(body, ".taskrail/local") || strings.Contains(body, ".taskrail/config.yml") {
			t.Errorf("%s derives a local storage path or reads storage configuration", name)
		}
		normalized := strings.Join(strings.Fields(body), " ")
		for _, observable := range append(entry.storageIndependent, entry.modeSpecific...) {
			if !strings.Contains(normalized, strings.Join(strings.Fields(observable), " ")) {
				t.Errorf("%s storage inventory observable missing %q", name, observable)
			}
		}
		if strings.Contains(body, "planning/artifacts/") {
			t.Errorf("%s uses a fixed logical artifact root instead of status.storage.artifacts_dir", name)
		}
		// T-634: planning_dir is configurable, so a command with the default path fails elsewhere.
		if command := defaultPlanningDirCommand.FindString(normalized); command != "" {
			t.Errorf("%s names the default planning directory in the command %s", name, command)
		}
		if strings.Contains(body, "<planning-dir>") && !strings.Contains(normalized, "take `storage.artifacts_dir` from `status --json` and remove the final `/artifacts`") {
			t.Errorf("%s uses <planning-dir> without saying how to find it", name)
		}
	}

	verify := readShippableSkill(t, "autonomous-verify")
	if strings.Index(verify, "status --json") > strings.Index(verify, "verify <task-id> --result pass") {
		t.Error("autonomous-verify must resolve status.storage.artifacts_dir before verification")
	}
	if strings.Index(verify, "verify <task-id> --result pass") > strings.Index(verify, "Confirm returned `artifact_dir`, `plan_path`, and `report_path`") {
		t.Error("autonomous-verify must confirm writer-created artifact paths after verification")
	}
	for _, name := range []string{"taskrail-spec-review", "taskrail-workflow-adversarial"} {
		body := strings.Join(strings.Fields(readShippableSkill(t, name)), " ")
		if !strings.Contains(strings.ToLower(body), "immediately before the non-dry-run publisher, apply the source-checkout guard.") {
			t.Errorf("%s must require the source-checkout guard immediately before publishing", name)
		}
	}
}

func TestShippableSkillsConsumeStructuredResultsAsJSON(t *testing.T) {
	required := map[string][]string{
		"autonomous-backlog":            {"}\" validate --json", "}\" next --json", "}\" start <task-id> --json", "}\" verify <task-id> --result pass --summary \"...\" --json", "}\" verify <task-id> --result fail --summary \"...\" --json", "}\" task new --follow-up <task-id> --title \"...\" --json", "}\" complete <task-id> --note \"...\" --json", "}\" block <task-id> --reason \"...\" --json"},
		"autonomous-task":               {"}\" validate --json", "}\" start <task-id> --json", "}\" verify <task-id> --result pass --summary \"...\" --json", "}\" verify <task-id> --result fail --summary \"...\" --json", "}\" task new --follow-up <task-id> --title \"...\" --json", "}\" complete <task-id> --note \"...\" --json", "}\" block <task-id> --reason \"...\" --json"},
		"autonomous-verify":             {"}\" validate --json", "}\" verify <task-id> --result pass --summary \"...\" --json", "}\" verify <task-id> --result fail --summary \"...\" --json", "}\" task new --follow-up <task-id> --title \"...\" --json", "}\" verify <task-id> --result fail --summary \"...\" --create-followup --json"},
		"autonomous-recovery":           {"../taskrail-repair/SKILL.md"},
		"autonomous-manual-test":        {"}\" validate --json"},
		"taskrail-loop":                 {"}\" loop --dry-run --json", "}\" loop", "--result-file <absolute-external-path>", "--parallel <n>", "--workspace-root <absolute-external-path>", "--clone-depth <n|full>", "--keep-workspaces <never|failure|always>", "--delivery <local|review>", "--review-adapter <path>", "--allow-prompt-override-sha256 <digest>", "-- <child-command> <args...>", "}\" lock status --json", "}\" recover <transaction-id>", "--take-over-lock <lock-id> --expect-sha256 <digest> --json", "--apply"},
		"taskrail-import":               {"}\" import --apply draft.json --json", "}\" validate --json"},
		"taskrail-retrofit":             {"}\" retrofit <notes.md> --json", "}\" retrofit --json", "}\" retrofit <notes.md> --apply --json", "}\" import --apply draft.json --json", "}\" validate --json"},
		"taskrail-repair":               {"}\" validate --json", "}\" repair --json", "}\" repair --apply --json"},
		"taskrail-spec":                 {"}\" spec list --json", "}\" spec show <version> --anchors --json", "}\" spec diff <current-version> <target-version> --json", "}\" spec activate <version> --json", "}\" task new --title \"...\" --area", "<anchor> --json", "}\" task repoint <id> --area <anchor> --dry-run --json", "}\" task repoint <id> --area <anchor> --json", "}\" spec add <version> --json", "}\" validate --json"},
		"taskrail-spec-review":          {"}\" spec show <version> --json", "}\" prompt render spec-consistency --spec <version> --review <proposal-dir>/round-1-consistency.json --json", "}\" review publish --type spec --proposal <proposal-dir> --destination <planning-dir>/reviews/spec/<version>/<session-id> --spec <version> --expect-spec-sha256 <digest> --json"},
		"taskrail-decompose":            {"}\" coverage --json", "}\" spec show <version> --json", "}\" spec show <version> --anchors --json", "}\" prompt render task-decomposition", "}\" prompt render task-decomposition-adversarial", "}\" review publish --type decomposition", "--dry-run --json", "}\" import --apply <published>/draft.json --expect-sha256 <draft-sha256> --review-manifest <published>/manifest.json --expect-review-sha256 <manifest-sha256> --json", "}\" validate --json"},
		"taskrail-gap":                  {"}\" coverage --gaps --json", "}\" coverage --gaps --area <anchor> --json", "}\" task new --title \"...\" --area <anchor> --json", "through the complete `taskrail-decompose` flow", "}\" validate --json"},
		"taskrail-task-review":          {"}\" task show <task-id> --json", "}\" spec show <version> --json", "}\" coverage --area <spec-anchor> --json", "}\" prompt render task-review --task <task-id> --review <proposal>/review.json --json", "}\" review publish --type task --proposal <proposal> --destination <destination> --task <task-id> --expect-task-sha256 <digest> --expect-spec-sha256 <digest> --dry-run --json", "}\" review publish --type task --proposal <proposal> --destination <destination> --task <task-id> --expect-task-sha256 <digest> --expect-spec-sha256 <digest> --json"},
		"taskrail-workflow-adversarial": {"}\" status --json", "}\" spec show <version> --json", "}\" task loop list --json", "}\" task show <task-id> --json", "}\" review show <memory> --json", "}\" prompt render workflow-adversarial --spec <version> --memory <memory> --review <proposal>/report.json --json", "}\" review publish --type workflow --proposal <proposal> --memory <memory> --destination <destination> --spec <version> --expect-spec-sha256 <digest> --expect-head <head> --expect-product-sha256 <digest>", "--dry-run --json"},
	}
	for _, name := range shippableSkills {
		body := strings.Join(strings.Fields(readShippableSkill(t, name)), " ")
		for _, command := range required[name] {
			command = strings.Join(strings.Fields(command), " ")
			if !strings.Contains(body, command) {
				t.Errorf("%s skill must reference %q", name, command)
			}
		}
	}
}

// Full-task skills must carry the complete lifecycle guidance because they can
// start, implement, review, and close a selected task without another workflow
// prompt supplying the missing branches.
func TestFullTaskSkillsFollowCanonicalLifecycle(t *testing.T) {
	for _, name := range []string{"autonomous-backlog", "autonomous-task"} {
		t.Run(name, func(t *testing.T) {
			body := strings.Join(strings.Fields(readShippableSkill(t, name)), " ")
			for _, want := range []string{
				"Do not open logical managed paths directly.",
				"one independently meaningful observable outcome",
				"reviewed decomposition or clarification",
				"Do not rewrite scope after lifecycle work begins.",
				"failing test whenever practical",
				"sandbox-first manual testing",
				"Follow the repository's documented manual-testing policy, including required manual testing for non-visible changes.",
				"If no repository policy exists, require manual testing for visible workflow behavior, not for every task.",
				"one fresh reviewer by default",
				"one to three reviewers, each with a named, non-duplicative lens",
				"`fix-now`, `separate-followup`, `blocked`, or `rejected`",
				"Implementation-review findings use only `fix-now`, `separate-followup`, `blocked`, and `rejected`; no other disposition is valid.",
				"Low-value, non-actionable observations are `rejected` with rationale.",
				"Current acceptance, specification, invariant, or evidence findings cannot use that mapping to evade repair.",
				"Repair all current-scope findings.",
				"second broad round is allowed only",
				"final-diff review",
				"objective closure evidence permits completion",
				"completed-unverified",
				"completed-audit-fail",
				"Never repeat completion or compensate with block.",
				"committed mode",
				"local mode",
				"status --json",
				"never force-add ignored Taskrail metadata",
				"Consolidate related observations into the fewest independently meaningful outcomes. When several follow-ups must compose, one names and verifies the integrated result.",
				"self-reported confidence, or a bare test-suite pass never replaces",
				"task release",
				"selected-task `verify --create-followup`",
				"never invoke `local promote`",
				"remain caller-owned",
			} {
				if !strings.Contains(body, want) {
					t.Errorf("%s skill must describe %q", name, want)
				}
			}
			for _, invented := range []string{"`report-only`", "`deferred`", "`ignored`"} {
				if strings.Contains(body, invented) {
					t.Errorf("%s skill contains invented finding disposition %s", name, invented)
				}
			}

			complete := strings.Index(body, "complete <task-id> --note \"...\" --json")
			pass := strings.Index(body, "verify <task-id> --result pass --summary \"...\" --json")
			if complete < 0 || pass < 0 || complete > pass {
				t.Errorf("%s skill must complete before passing verification", name)
			}
			block := strings.Index(body, "block <task-id> --reason \"...\" --json")
			fail := strings.Index(body, "verify <task-id> --result fail --summary \"...\" --json")
			if block < 0 || fail < 0 || block > fail {
				t.Errorf("%s skill must block before failing verification", name)
			}

			cannotProceedStart := strings.Index(body, "If work cannot proceed")
			reworkStart := strings.Index(body, "For deliberate rework")
			if cannotProceedStart < 0 || reworkStart < 0 || cannotProceedStart > reworkStart {
				t.Errorf("%s skill must define distinct cannot-proceed and rework branches", name)
			} else {
				cannotProceed := body[cannotProceedStart:reworkStart]
				cannotProceedBlock := strings.Index(cannotProceed, "block <task-id> --reason \"...\" --json")
				cannotProceedFail := strings.Index(cannotProceed, "verify <task-id> --result fail --summary \"...\" --json")
				if cannotProceedBlock < 0 || cannotProceedFail < 0 || cannotProceedBlock > cannotProceedFail {
					t.Errorf("%s skill must block then fail verification in its cannot-proceed branch", name)
				}
				if strings.Contains(cannotProceed, "complete <task-id>") {
					t.Errorf("%s skill must not complete in its cannot-proceed branch", name)
				}
				if !strings.Contains(cannotProceed, "check its exit") || !strings.Contains(cannotProceed, "and stop.") {
					t.Errorf("%s skill must check and stop after its cannot-proceed branch", name)
				}
			}

			if !strings.Contains(body, "Immediately before every state writer, apply the source-checkout guard") {
				t.Errorf("%s skill must require a source-checkout guard immediately before every writer", name)
			}
			if strings.Contains(body, ".taskrail/local") {
				t.Errorf("%s skill must not derive a local managed path", name)
			}
		})
	}
}

// T-404: both full-task skills must state one unambiguous action for a todo task
// that fails the pre-start sizing gate, so request wording such as asking for a
// positive workflow can never push a gate-failing task into `start`.
func TestFullTaskSkillsShareOnePreStartGateBranch(t *testing.T) {
	const (
		gateOpen  = "Apply the outcome-focused sizing rubric"
		gateClose = "Run `" + skillEntryPoint + " start <task-id> --json`"
	)
	regions := map[string]string{}
	for _, name := range []string{"autonomous-backlog", "autonomous-task"} {
		t.Run(name, func(t *testing.T) {
			body := strings.Join(strings.Fields(readShippableSkill(t, name)), " ")
			open := strings.Index(body, gateOpen)
			closed := strings.Index(body, gateClose)
			if open < 0 || closed < 0 || open > closed {
				t.Fatalf("%s skill must state the sizing gate before the start instruction", name)
			}
			region := body[open:closed]
			regions[name] = region

			if !strings.Contains(region, "before any `start`") {
				t.Errorf("%s skill must state the gate precedes any start", name)
			}
			if !strings.Contains(region, "regardless of request wording") {
				t.Errorf("%s skill must state request wording cannot override the gate", name)
			}
			if !strings.Contains(region, "never start it") {
				t.Errorf("%s skill must forbid starting a gate-failing todo task", name)
			}
			block := strings.Index(region, "block <task-id> --reason \"...\" --json")
			fail := strings.Index(region, "verify <task-id> --result fail --summary \"...\" --json")
			if block < 0 || fail < 0 || block > fail {
				t.Errorf("%s skill must block with a reason before failing verification in its pre-start gate branch", name)
			}
			if strings.Contains(region, "start <task-id> --json") {
				t.Errorf("%s skill pre-start gate branch must not contain the start writer", name)
			}
		})
	}
	if len(regions) == 2 && regions["autonomous-backlog"] != regions["autonomous-task"] {
		t.Error("autonomous-backlog and autonomous-task must state the identical pre-start gate branch")
	}
}

// T-405: autonomous-manual-test derives its steps from the target task's
// acceptance criteria, so it must define what happens when those criteria are
// missing or placeholder scaffold text. The paired evaluation showed a run
// could otherwise adopt the request's expected observation as improvised
// criteria and report pass; the skill contract has to make that impossible.
func TestManualTestSkillDefinesPlaceholderAcceptanceOutcome(t *testing.T) {
	assertSkillReferences(t, "autonomous-manual-test",
		"missing or placeholder acceptance criteria",
		"stated non-pass outcome (fail or stop)",
		"write the report with verdict fail, or stop the run before report writing",
		"improvised criteria never support a pass",
	)
}

func TestManualTestSkillExercisesAdopterProduct(t *testing.T) {
	assertSkillReferences(t, "autonomous-manual-test",
		"Read the adopting repository's documented manual-test modes",
		"Exercise the affected product's user-facing flows",
		"Use Taskrail commands as the product under test only when they are the subject of the task",
		"Without documented modes, prefer a temporary sandbox",
		"storage.artifacts_dir",
		"delete their directories and files as part of the step 8 cleanup",
		"Never commit ephemeral manual-test evidence or temporary manual test code",
		"Do not mutate external systems, production data, credentials, billed resources, live services, or resources outside the repository",
		"except the run's owned disposable test sandbox",
		"stop for a human rather than guessing",
	)
	if strings.Contains(readShippableSkill(t, "autonomous-manual-test"), "Exercise normal `"+skillEntryPoint+" ...` flows") {
		t.Error("manual testing must exercise the adopter's product, not default to Taskrail flows")
	}
}

// The loop skill is the interactive parent supervisor, not another coordinator.
// Its instructions must bind every mutating launch to a reviewed dry-run and
// leave selection, lifecycle, integration, delivery, and recovery writes to the
// Taskrail command or an explicitly caller-owned adapter.
func TestTaskrailLoopSkillSupervisesOneConfirmedInvocation(t *testing.T) {
	assertSkillReferences(t, "taskrail-loop",
		"safe defaults",
		"missing provider command",
		"dry-run",
		"explicit confirmation",
		"result file",
		"exactly once",
		"deterministic rank",
		"coordinator",
		"does not select a task",
		"does not cherry-pick",
		"does not stage",
		"does not commit",
		"does not merge",
		"does not push",
		"not_checked",
		"checks: pass",
		"caller-owned adapter",
		"external evidence",
		"action: run",
		"action:none",
		"action:invalid",
		"A `result` carries the terminal diagnostic",
		"A postflight `error` carries that diagnostic under `error.details`",
		"error.details",
		"common error",
		"may include a recovery record",
		"`error.details.recovery`",
		"malformed",
		"absent file",
		"lock status",
		"take-over-lock",
		"completed_unverified",
		"no retry",
		"fresh dry-run",
		"new result destination",
		"no background wait",
		"never automatically relaunch",
	)
}

func TestShippableSkillsNameExactTextExceptions(t *testing.T) {
	exceptions := map[string]string{
		"taskrail-spec":     "spec show <version>` is an exact-text exception",
		"taskrail-import":   "--emit-prompt` is an exact-text exception",
		"taskrail-retrofit": "--emit-prompt` is an exact-text exception",
	}
	for name, exception := range exceptions {
		assertSkillReferences(t, name, exception)
	}
}

func TestDecomposeSkillDefinesReviewedV2Flow(t *testing.T) {
	assertSkillReferences(t, "taskrail-decompose",
		"ImportDraft v2",
		"schema-2 post-spec review bundle",
		"Schema-1 post-spec bundles remain readable historical records",
		"final post-spec manifest",
		"If the selected spec is active",
		"If it is inactive, enumerate its live anchors",
		"inactive session is draft/review-only",
		"Every normative requirement has one quote or line-range source",
		"at most two passes",
		"fresh-context",
		"exact SHA-256",
		"source freshness",
		"prompt resolution changes",
		"abandons the session",
		"one outcome",
		"do-not-split",
		"integrated-behavior owner",
		"durable-oracle",
		"implicitly held",
		"Preview publication",
		"Never apply proposal bytes",
	)
}

func TestDecomposeSkillTreatsRepositorySetupAsCallerOwned(t *testing.T) {
	assertSkillReferences(t, "taskrail-decompose",
		"Repository Preflight",
		"already initialized",
		"read-only preflight",
		"Do not run `"+skillEntryPoint+" init`",
		"Stop without changing repository state",
	)
}

func TestSDDHandoffSkillPreservesConservativeBoundary(t *testing.T) {
	const name = "taskrail-sdd-handoff"
	embedded := embeddedSkillFiles(t)
	prefix := name + "/references/"
	references := map[string]bool{}
	for path := range embedded {
		if strings.HasPrefix(path, prefix) {
			references[strings.TrimPrefix(path, prefix)] = true
		}
	}
	if len(references) != 2 || !references["openspec.md"] || !references["spec-kit.md"] {
		t.Errorf("%s references = %v, want exactly openspec.md and spec-kit.md", name, references)
	}

	assertSkillReferences(t, name,
		"operator-selected local artifact set",
		"content rather than directory names",
		"assumptions",
		"unresolved decisions",
		"stop for operator review",
		"taskrail-spec",
		"taskrail-import",
		"taskrail-decompose",
		"spec show <version> --anchors --json",
		"omit `loop_policy` and `loop_reason`",
		"implicitly held",
		"no automatic apply",
		"does not prove provenance, approval, completeness, synchronization, change detection, round-trip fidelity, or continuing ownership",
	)

	assertSkillReferences(t, name,
		"does not add a binary adapter, provider API, synchronization service, provenance store, or format conversion",
	)
}

func TestSDDHandoffSkillRefusesAmbiguousEvidence(t *testing.T) {
	const name = "taskrail-sdd-handoff"
	assertSkillReferences(t, name,
		"filename that suggests approval",
		"Stop for operator review when approval, ownership, conflicting requirements or requirement meaning, semantic sizing (including whether to split or merge), integration ownership, dependencies, or target anchors are ambiguous, or when incomplete task evidence prevents a decision. Do not guess task boundaries",
		"Do not create specs or tasks, invoke `import --apply`, change lifecycle state, or publish review evidence",
	)
	for _, skill := range []string{name, "taskrail-task-review"} {
		assertSkillReferences(t, skill,
			"one independently meaningful user, operator, or system outcome",
			"Split when parts deliver independently useful outcomes with separate acceptance or oracles",
			"one task must own any required integrated behavior",
			"Keep work together when its code, tests, documentation, migration, or cross-layer changes only establish value as one observable result",
			"Never split by file, layer, component, implementation phase, discipline, or an arbitrary estimate",
		)
	}

	embedded := embeddedSkillFiles(t)
	for _, path := range []string{
		name + "/references/openspec.md",
		name + "/references/spec-kit.md",
	} {
		content, ok := embedded[path]
		if !ok {
			t.Errorf("missing %s", path)
			continue
		}
		content = strings.Join(strings.Fields(content), " ")
		if !strings.Contains(content, "does not prove provenance, approval, completeness, synchronization, change detection, round-trip fidelity, or continuing ownership of source artifacts") {
			t.Errorf("%s must state the full source-artifact limitation", path)
		}
	}
}

func TestImportSkillDocumentsV1CompatibilityAndImplicitHold(t *testing.T) {
	assertSkillReferences(t, "taskrail-import",
		"ImportDraft v1",
		"legacy `body` member is accepted but ignored",
		"does not certify semantic sizing",
		"omit `loop_policy` and `loop_reason`",
		"implicitly held",
	)
}

// Shippable skills create tasks through the real command, not hand-authored
// markdown (Decision 3 in the productization contract). Matches the resolved
// subcommand tail, not the binary prefix, since the entry point renders as
// `"${TASKRAIL:-taskrail}" task new` (T-051).
func TestShippableSkillsUseTaskNew(t *testing.T) {
	for _, name := range taskAuthoringSkills {
		if !strings.Contains(readShippableSkill(t, name), "}\" task new") {
			t.Errorf("shippable skill %s must reference '}\" task new' for task creation", name)
		}
	}
}

// The import skill drives the agent-in-the-loop import path (T-034): it invokes
// the installed binary's emit-prompt and apply steps, never a built-in LLM call.
func TestImportSkillInvokesImportCommand(t *testing.T) {
	assertSkillReferences(t, "taskrail-import", "}\" import", "--emit-prompt", "--apply")
}

// The decompose skill composes the shipped spec-decomposition primitives (T-098):
// it finds uncovered active-spec areas with `coverage --json`, confirms their live
// anchors with `spec show --anchors`, then authors tasks through `import --apply`
// and closes with a validate. It authors via import, not `task new`, so it stays
// out of taskAuthoringSkills like taskrail-import. Anchoring on resolved subcommand
// tails (not bare flags) keeps the assertion from passing on unrelated prose.
func TestDecomposeSkillComposesSpecPrimitives(t *testing.T) {
	assertSkillReferences(t, "taskrail-decompose",
		"}\" coverage --json",
		"}\" spec show <version> --anchors",
		"}\" import --apply",
		"}\" validate",
	)
}

// The gap skill composes the structural gap detector with an agent's semantic
// review (T-101): it runs `coverage --gaps --json` for mechanical candidates, then
// routes the agent's judgement-derived candidates to human promotion via `task new`
// or the reviewed `taskrail-decompose` flow, never auto-creating state. Anchoring on
// resolved subcommand tails (not bare flags) keeps the assertion from passing on
// unrelated prose; the "structural"/"semantic" terms guard that the
// mechanical-vs-judgement split stays documented.
func TestGapSkillComposesStructuralAndSemantic(t *testing.T) {
	assertSkillReferences(t, "taskrail-gap",
		"}\" coverage --gaps --json",
		"}\" task new",
		"structural",
		"semantic",
	)
}

func TestTaskReviewSkillPreservesAdvisoryDigestBoundBoundary(t *testing.T) {
	assertSkillReferences(t, "taskrail-task-review",
		"exactly one `review.json`",
		"schema v1",
		"`prompt_contract_version`, `prompt_template_sha256`, `prompt_source`",
		"outcome/spec alignment",
		"do-not-split test",
		"integrated delivery",
		"task author <task-id>",
		"task dependency add <task-id> <dependency-id>",
		"task dependency remove <task-id> <dependency-id>",
		"reviewed implicit-hold follow-up",
		"never changes task status, task-local loop policy",
		"When the selected task's referenced spec is active",
		"historical or future spec",
		"explicitly invoked consuming workflow or the human",
		"do not start another review session",
		"remain reviewable but are not authored through this skill",
	)
}

// T-406: the v0.5.0 paired evaluation published an empty findings array for a
// scaffold whose description, acceptance, and verification were all TODO, so a
// clean review of unauthored work was possible. The skill contract must force
// a finding, or an explicit refusal, whenever the reviewed task's outcome,
// acceptance, or verification is placeholder text.
func TestTaskReviewSkillRequiresFindingForPlaceholderTaskBodies(t *testing.T) {
	assertSkillReferences(t, "taskrail-task-review",
		"placeholder text",
		"at least one finding",
		"never publish an empty findings array",
	)
}

func TestWorkflowAdversarialSkillPreservesSandboxedReportOnlyBoundary(t *testing.T) {
	assertSkillReferences(t, "taskrail-workflow-adversarial",
		"exact `review_not_found`",
		"at most three",
		"clean attached source worktree",
		"isolated sandbox",
		"terminal observable evidence",
		"Manual evidence requires all four nullable members to be null.",
		"Only command or file evidence",
		"cleanup failure",
		"exactly one strict transient `report.json`",
		"stale",
		"finding dispositions",
		"never writes `INDEX.json` or a final run file directly",
		"never edits product code, specs, tasks, lifecycle status, task-local loop policy, verification results, or Git history",
		"never promotes a finding",
		"committed and local storage modes",
		"fresh context",
		"same-context",
		"Exact V1 Derivation Reference",
		"never stages, commits, merges, pushes",
		"index_sha256_after",
		// The publisher reads a committed spec from the HEAD tree, and leaves every
		// review out of the product digest (T-504).
		"over the spec's `HEAD` blob",
		"excluding the complete `<planning-dir>/reviews/` directory",
		"two-space indentation",
		"SetEscapeHTML(false)",
		"256 KiB",
		"256 surface rows",
	)
}

// The retrofit skill drives the guided bootstrap end to end (T-043): dry-run
// detection, an explicit --apply, then the emit-prompt -> import --apply adopt
// path that persists reviewed tasks (T-042), closing with a validate.
func TestRetrofitSkillDrivesGuidedFlow(t *testing.T) {
	// Anchor on the full workflow commands, not bare flags: a bare "--apply"
	// would also match the Rules prose, so the assertion must not pass if the
	// apply/emit-prompt workflow steps were dropped.
	assertSkillReferences(t, "taskrail-retrofit",
		"}\" retrofit <notes.md> --apply",
		"}\" retrofit <notes.md> --emit-prompt",
		"}\" import --apply",
		"}\" validate",
	)
}

// The repair skill drives the conservative dry-run -> apply -> re-validate loop
// through the installed binary, so autonomous-recovery no longer needs to bypass
// the CLI (skills-productization.md, T-050).
func TestRepairSkillDrivesConservativeLoop(t *testing.T) {
	assertSkillReferences(t, "taskrail-repair",
		"}\" repair",
		"}\" repair --apply",
		"}\" validate",
	)
}

// The repair skill covers the parallel-PR merge-conflict scenario (T-089): a
// conflicting STATE.md is never hand-merged. Because STATE.md is a projection of
// the task files, the conflict is sidestepped — take either side, then
// `repair --apply` re-projects from the merged task files. The assertion anchors
// on the conflict framing, the resolution command, and the boundary repair will
// not cross (a real conflict on the same task file stays human-resolved), so it
// fails if any of the three is dropped.
func TestRepairSkillCoversStateConflict(t *testing.T) {
	assertSkillReferences(t, "taskrail-repair",
		"conflict",
		"take either side",
		"}\" repair --apply",
		"task file",
	)
}

// The spec skill must cover the packaged spec workflow command surface.
func TestSpecSkillCoversSpecCommands(t *testing.T) {
	assertSkillReferences(t, "taskrail-spec",
		"}\" spec show",
		"--anchors",
		"}\" spec list",
		"}\" spec diff",
		"}\" spec activate",
		"}\" spec add",
		"}\" task new",
		"}\" task repoint",
		"--area",
	)
}

func TestSpecReviewSkillStagesIndependentDigestBoundLenses(t *testing.T) {
	assertSkillReferences(t, "taskrail-spec-review",
		"four independent",
		"when supported, use separate contexts",
		"without earlier conclusions as facts",
		"one schema-v1 JSON object",
		"round-1-consistency.json",
		"declared round history",
		"unverified-caller-recorded-claims",
		"must stop rather than manufacture them",
		"never author dispositions, approval times, or identity claims",
		"exactly one disposition",
		"`round`, `finding_id`, `lens`, `severity`, `disposition`, `rationale`",
		"must equal the referenced finding",
		"`resulting_spec_ref` is required for accepted",
		"`target_version` is required for deferred",
		"a high or medium finding cannot be deferred",
		"all four lens observations",
		"prompt-template drift",
		"Additions never silently expand scope",
		"never edit or activate specs",
		"never create tasks",
		"<artifacts-dir>/review-proposals/spec/<session-id>",
		"review publish --type spec",
		"disclosed rather than discarded",
		"never erase earlier findings",
		"repeats_earlier_spec",
	)
}

// Dogfooding-only skills stay out of the shippable directory entirely.
func TestDogfoodingOnlySkillsAreNotShipped(t *testing.T) {
	for _, name := range dogfoodingOnlySkills {
		if _, err := os.Stat(shippableSkillPath(name)); err == nil {
			t.Errorf("dogfooding-only skill %s must not appear in the shippable set", name)
		}
	}
}

// TestEmbeddedPackageMatchesDeclaredShippableSet asserts the embedded package
// ships exactly the declared skills — no more, no less. Unlike the dogfooding-only
// guard above (vacuous while that list is empty), this catches the concrete risk:
// a skill directory added to internal/taskrail/skills/ but never declared in
// shippableSkills would silently ship undocumented and unasserted. It also fails
// if a declared skill's directory disappears from the package.
func TestEmbeddedPackageMatchesDeclaredShippableSet(t *testing.T) {
	declared := map[string]bool{}
	for _, name := range shippableSkills {
		declared[name] = true
	}
	packaged := map[string]bool{}
	for rel := range embeddedSkillFiles(t) {
		packaged[strings.SplitN(rel, "/", 2)[0]] = true
	}
	for name := range packaged {
		if !declared[name] {
			t.Errorf("embedded package ships %q, which is not declared in shippableSkills", name)
		}
	}
	for name := range declared {
		if !packaged[name] {
			t.Errorf("declared shippable skill %q has no directory in the embedded package", name)
		}
	}
}

func TestShippableSkillRegistryRejectsMissingOrRepeatedRoots(t *testing.T) {
	original := slices.Clone(shippableSkills)
	t.Cleanup(func() { shippableSkills = original })

	shippableSkills = original[1:]
	if _, err := packagedSkillFiles(); err == nil || !strings.Contains(err.Error(), "not registered") {
		t.Fatalf("packagedSkillFiles missing-root error = %v, want unregistered-root rejection", err)
	}

	shippableSkills = append(slices.Clone(original), original[0])
	if _, err := packagedSkillFiles(); err == nil || !strings.Contains(err.Error(), "repeats") {
		t.Fatalf("packagedSkillFiles repeated-root error = %v, want duplicate-registry rejection", err)
	}
}
