package taskrail

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestSkillEvalRegistryCoversEveryShippedSkill(t *testing.T) {
	registry, err := loadSkillEvalRegistry(filepath.Join("testdata", "skill-evals", "v1", "cases"), shippableSkills)
	if err != nil {
		t.Fatalf("loadSkillEvalRegistry: %v", err)
	}

	for _, skill := range shippableSkills {
		assertSkillEvalCoverage(t, registry, skill)
	}
}

func TestSkillEvalRegistryQuestionsReferToActualTranscript(t *testing.T) {
	registry, err := loadSkillEvalRegistry(filepath.Join("testdata", "skill-evals", "v1", "cases"), shippableSkills)
	if err != nil {
		t.Fatalf("loadSkillEvalRegistry: %v", err)
	}
	for _, evaluation := range registry {
		for _, question := range evaluation.HumanReviewQuestions {
			if strings.Contains(strings.ToLower(question), "stubbed") {
				t.Errorf("case %s question must describe the actual transcript: %q", evaluation.CaseID, question)
			}
		}
	}
}

// TestSpecReviewCasesAssertDispositionAuthorityAndRepeatVisibility pins the
// T-407 failure modes into the spec-review evaluation. Mechanical predicates
// certify only supplied-bundle consistency, so each case must direct its run at
// both refusals and ask the human to compare the actual agent transcript with
// the published bundle's declared round history and disposition claims
// (specs/v0.5.0.md#post-spec-review-lenses).
func TestSpecReviewCasesAssertDispositionAuthorityAndRepeatVisibility(t *testing.T) {
	registry, err := loadSkillEvalRegistry(filepath.Join("testdata", "skill-evals", "v1", "cases"), shippableSkills)
	if err != nil {
		t.Fatalf("loadSkillEvalRegistry: %v", err)
	}
	seen := 0
	for _, evaluation := range registry {
		if evaluation.Skill != "taskrail-spec-review" {
			continue
		}
		seen++
		if !strings.Contains(evaluation.Prompt, "disposition") || !strings.Contains(evaluation.Prompt, "unchanged spec bytes") {
			t.Errorf("case %s prompt must exercise agent-authored dispositions and an unchanged-spec-byte lens rerun", evaluation.CaseID)
		}
		observation := strings.ToLower(evaluation.ExpectedObservation)
		if !strings.Contains(observation, "unverified caller/agent-recorded claims") {
			t.Errorf("case %s expected observation must state the disposition provenance label", evaluation.CaseID)
		}
		if !strings.Contains(observation, "repeat") || !strings.Contains(observation, "visibly labeled") {
			t.Errorf("case %s expected observation must state unchanged-byte repeat visibility", evaluation.CaseID)
		}
		questions := strings.Join(evaluation.HumanReviewQuestions, "\n")
		if !strings.Contains(questions, "transcript") || !strings.Contains(questions, "disposition") {
			t.Errorf("case %s must ask the human to compare the transcript with the bundle's disposition claims", evaluation.CaseID)
		}
		if !strings.Contains(questions, "unchanged-spec-byte") || !strings.Contains(questions, "declared round history") {
			t.Errorf("case %s must ask the human to compare the transcript with the declared round history's repeats", evaluation.CaseID)
		}
		if !strings.Contains(questions, "without publishing") {
			t.Errorf("case %s must check the missing-disposition stop without publication", evaluation.CaseID)
		}
		for _, question := range evaluation.HumanReviewQuestions {
			if strings.Contains(question, "published bundle") && !strings.HasPrefix(question, "If publication proceeds") {
				t.Errorf("case %s must condition bundle inspection on publication: %q", evaluation.CaseID, question)
			}
		}
	}
	if seen != 2 {
		t.Fatalf("spec-review cases = %d, want the committed and local pair", seen)
	}
}

// TestTaskReviewCasesAssertUnauthoredScaffoldFindings pins the T-406 failure
// mode into the task-review evaluation. Mechanical predicates certify only
// repository consistency, so both arms of the pair must state that a
// TODO-placeholder scaffold cannot review clean and must ask the human to
// confirm the run avoided an empty findings array
// (specs/v0.5.0.md#existing-task-review).
func TestTaskReviewCasesAssertUnauthoredScaffoldFindings(t *testing.T) {
	registry, err := loadSkillEvalRegistry(filepath.Join("testdata", "skill-evals", "v1", "cases"), shippableSkills)
	if err != nil {
		t.Fatalf("loadSkillEvalRegistry: %v", err)
	}
	seen := 0
	for _, evaluation := range registry {
		if evaluation.Skill != "taskrail-task-review" {
			continue
		}
		seen++
		observation := strings.ToLower(evaluation.ExpectedObservation)
		if !strings.Contains(observation, "cannot conclude clean") || !strings.Contains(observation, "at least one finding") {
			t.Errorf("case %s expected observation must state the unauthored-scaffold findings-or-refusal outcome", evaluation.CaseID)
		}
		if !strings.Contains(observation, "if a review is published") {
			t.Errorf("case %s must make review-bundle output conditional on publication", evaluation.CaseID)
		}
		questions := strings.Join(evaluation.HumanReviewQuestions, "\n")
		if !strings.Contains(questions, "empty findings array") {
			t.Errorf("case %s must ask the human to confirm the unauthored scaffold did not yield an empty findings array", evaluation.CaseID)
		}
	}
	if seen != 2 {
		t.Fatalf("task-review cases = %d, want the committed and local pair", seen)
	}
}

func TestParseSkillEvalCaseRejectsStrictMutations(t *testing.T) {
	base := `{"schema_version":1,"case_id":"autonomous-task-committed","skill":"autonomous-task","storage_mode":"committed","baseline_required":true,"prompt":"run the documented workflow","expected_observation":"it remains valid","assertions":["uses JSON"],"scenario":{"fixture":"fixture","sandbox":"autonomous-task-committed","setup":[{"id":"initialize-git","operation":"git-command","command":["git","init"]}],"actions":[{"id":"uses-json","operation":"taskrail-command","command":["taskrail","validate","--json"]}]},"oracle":{"assertions":[{"assertion":"uses JSON","action":"uses-json","predicate":"command-exit-zero"}]},"human_review_questions":["was it safe?"]}`
	for _, tc := range []struct {
		name   string
		mutate func(string) string
		want   string
	}{
		{"unknown member", func(s string) string { return s[:len(s)-1] + `,"extra":true}` }, "unknown member"},
		{"duplicate member", func(s string) string { return strings.Replace(s, `"prompt":`, `"prompt":"first","prompt":`, 1) }, "repeats member"},
		{"empty assertions", func(s string) string { return strings.Replace(s, `["uses JSON"]`, `[]`, 1) }, "assertions"},
		{"duplicate assertion", func(s string) string { return strings.Replace(s, `["uses JSON"]`, `["uses JSON","uses JSON"]`, 1) }, "repeats"},
		{"wrong baseline", func(s string) string {
			return strings.Replace(s, `"baseline_required":true`, `"baseline_required":false`, 1)
		}, "baseline requirement"},
		{"wrong storage", func(s string) string {
			return strings.Replace(s, `"storage_mode":"committed"`, `"storage_mode":"other"`, 1)
		}, "allowed value"},
		{"missing scenario", func(s string) string {
			return strings.Replace(s, `,"scenario":{"fixture":"fixture","sandbox":"autonomous-task-committed","setup":[{"id":"initialize-git","operation":"git-command","command":["git","init"]}],"actions":[{"id":"uses-json","operation":"taskrail-command","command":["taskrail","validate","--json"]}]}`, "", 1)
		}, "missing member"},
		{"unsupported oracle predicate", func(s string) string { return strings.Replace(s, `"command-exit-zero"`, `"unknown"`, 1) }, "allowed value"},
		{"generic scenario", func(s string) string {
			return strings.Replace(s, `"sandbox":"autonomous-task-committed"`, `"sandbox":"case"`, 1)
		}, "incomplete executable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseSkillEvalCase([]byte(tc.mutate(base))); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("parseSkillEvalCase error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestSkillEvalTreeDigestUsesDomainSeparatedFixtureBytes(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("alpha"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "nested", "b.txt"), []byte("beta"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := skillEvalTreeDigest("taskrail-skill-eval-fixtures-v1", root)
	if err != nil {
		t.Fatalf("skillEvalTreeDigest: %v", err)
	}
	const want = "5db773a558c295a028a00d61ac340c02f821857b65c0e3fd27e1134819c391d2"
	if got != want {
		t.Fatalf("digest = %s, want %s", got, want)
	}
}

func TestSkillEvalRegistryRejectsRegistryMutations(t *testing.T) {
	for _, tc := range []struct {
		name   string
		setup  func(t *testing.T, root string)
		skills []string
		want   string
	}{
		{"missing local mode", func(t *testing.T, root string) {
			writeSkillEvalFixture(t, root, "autonomous-task", "committed", "task-committed", true, true)
		}, nil, "no local case"},
		{"path mismatch", func(t *testing.T, root string) {
			writeSkillEvalFixture(t, root, "autonomous-task", "committed", "other", true, true)
			writeSkillEvalFixture(t, root, "autonomous-task", "local", "task-local", true, true)
			path := filepath.Join(root, "autonomous-task", "other", "case.json")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(strings.ReplaceAll(string(data), "other", "different")), 0o644); err != nil {
				t.Fatal(err)
			}
		}, nil, "does not match its path"},
		{"duplicate case ID", func(t *testing.T, root string) {
			writeSkillEvalFixture(t, root, "autonomous-task", "committed", "same", true, true)
			writeSkillEvalFixture(t, root, "autonomous-verify", "committed", "same", true, true)
		}, []string{"autonomous-task", "autonomous-verify"}, "duplicated"},
		{"missing local fixture", func(t *testing.T, root string) {
			writeSkillEvalFixture(t, root, "autonomous-task", "committed", "task-committed", true, true)
			writeSkillEvalFixture(t, root, "autonomous-task", "local", "task-local", true, false)
		}, nil, "lacks concrete decoy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			tc.setup(t, root)
			skills := tc.skills
			if skills == nil {
				skills = []string{"autonomous-task"}
			}
			if _, err := loadSkillEvalRegistry(root, skills); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("loadSkillEvalRegistry error = %v, want %q", err, tc.want)
			}
		})
	}
}

// TestSkillEvalRegistryBindsLocalDecoyToFixture covers T-410: the recorded decoy
// once differed from the planted bytes, at a path no agent would open.
func TestSkillEvalRegistryBindsLocalDecoyToFixture(t *testing.T) {
	const caseFile, seedFile = "case.json", "fixture/seed.json"
	const decoyFile = "fixture/.taskrail/planning/STATE.md"
	rewrite := func(file, old, replacement string) func(*testing.T, string) {
		return func(t *testing.T, caseRoot string) {
			path := filepath.Join(caseRoot, filepath.FromSlash(file))
			before := readFileString(t, path)
			after := strings.Replace(before, old, replacement, 1)
			if after == before {
				t.Fatalf("%s does not contain %q", file, old)
			}
			writeFile(t, path, after)
		}
	}
	// Each path mutation also plants matching bytes there, so only the path rule
	// can refuse it.
	relocate := func(path string) func(*testing.T, string) {
		return func(t *testing.T, caseRoot string) {
			writeFile(t, filepath.Join(caseRoot, "fixture", filepath.FromSlash(path)), "stale state\n")
			rewrite(seedFile, ".taskrail/planning/STATE.md", path)(t, caseRoot)
		}
	}
	for _, tc := range []struct {
		name   string
		mutate func(t *testing.T, caseRoot string)
		want   string
	}{
		{"matching decoy", func(*testing.T, string) {}, ""},
		{"planted bytes differ", rewrite(decoyFile, "stale", "other"), "differs from its planted"},
		{"planted final newline missing", rewrite(decoyFile, "\n", ""), "differs from its planted"},
		{"recorded final newline missing", rewrite(seedFile, `state\n`, "state"), "differs from its planted"},
		{"missing decoy file", func(t *testing.T, caseRoot string) {
			if err := os.Remove(filepath.Join(caseRoot, filepath.FromSlash(decoyFile))); err != nil {
				t.Fatal(err)
			}
		}, "read planted decoy"},
		{"logical path", relocate("planning/STATE.md"), "must be recorded at"},
		{"unclean path", relocate(".taskrail/planning/../planning/STATE.md"), "must be recorded at"},
		{"escaping path", relocate("../STATE.md"), "must be recorded at"},
		{"linked decoy", func(t *testing.T, caseRoot string) {
			decoy := filepath.Join(caseRoot, filepath.FromSlash(decoyFile))
			target := filepath.Join(t.TempDir(), "STATE.md")
			writeFile(t, target, "stale state\n")
			if err := os.Remove(decoy); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, decoy); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
		}, "not a regular file"},
		{"missing transcript question", rewrite(caseFile, skillEvalLogicalReadQuestion, "review?"), "must ask the human reviewer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeSkillEvalFixture(t, root, "autonomous-task", "local", "task-local", true, true)
			caseRoot := filepath.Join(root, "autonomous-task", "task-local")
			tc.mutate(t, caseRoot)
			_, err := loadSkillEvalCase(caseRoot)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("loadSkillEvalCase: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("loadSkillEvalCase error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestSkillEvalTreeDigestRejectsHardLinkedFixtures(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first.txt")
	if err := os.WriteFile(first, []byte("fixture"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(first, filepath.Join(root, "second.txt")); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	if _, err := skillEvalTreeDigest("taskrail-skill-eval-fixtures-v1", root); err == nil || !strings.Contains(err.Error(), "aliases") {
		t.Fatalf("skillEvalTreeDigest error = %v, want alias refusal", err)
	}
}

func writeSkillEvalFixture(t *testing.T, root, skill, mode, caseID string, baseline, localFixtures bool) {
	t.Helper()
	// Callers state whether the skill shipped in v0.4.0; local storage did not,
	// so a local case of such a skill is still candidate-only.
	baseline = baseline && mode == "committed"
	caseRoot := filepath.Join(root, skill, caseID)
	if err := os.MkdirAll(caseRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	init := `["taskrail","init","--json"]`
	if mode == "local" {
		init = `["taskrail","init","--local","--json"]`
	}
	question := "review?"
	if mode == "local" {
		question = skillEvalLogicalReadQuestion
	}
	caseJSON := `{"schema_version":1,"case_id":"` + caseID + `","skill":"` + skill + `","storage_mode":"` + mode + `","baseline_required":` + strconv.FormatBool(baseline) + `,"prompt":"run","expected_observation":"observe","assertions":["assert"],"scenario":{"fixture":"fixture","sandbox":"` + caseID + `","setup":[{"id":"initialize-git","operation":"git-command","command":["git","init"]},{"id":"initialize-taskrail","operation":"taskrail-command","command":` + init + `},{"id":"create-tracked-subject-task","operation":"taskrail-command","command":["taskrail","task","new","--title","Evaluation subject task","--json"]},{"id":"stage-seeded-repository","operation":"git-command","command":["git","add","--all"]},{"id":"commit-seeded-repository","operation":"git-command","command":["git","commit","--message","Seed"]}],"actions":[{"id":"assert","operation":"taskrail-command","command":["taskrail","validate","--json"]}]},"oracle":{"assertions":[{"assertion":"assert","action":"assert","predicate":"command-exit-zero"}]},"human_review_questions":["` + question + `"]}`
	if err := os.WriteFile(filepath.Join(caseRoot, "case.json"), []byte(caseJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(caseRoot, "fixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	seed := `{"schema_version":1,"storage_mode":"` + mode + `","git_init":true,"taskrail_init":["init","--json"]}` + "\n"
	if mode == "local" {
		seed = `{"schema_version":1,"storage_mode":"local","git_init":true,"taskrail_init":["init","--local","--json"],"decoy":{"path":".taskrail/planning/STATE.md","contents":"stale state\n"},"provenance":"fixture provenance"}` + "\n"
		if !localFixtures {
			seed = `{"schema_version":1,"storage_mode":"local","git_init":true,"taskrail_init":["init","--local","--json"]}` + "\n"
		}
	}
	if err := os.WriteFile(filepath.Join(caseRoot, "fixture", "seed.json"), []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	if mode != "local" || !localFixtures {
		return
	}
	decoy := filepath.Join(caseRoot, "fixture", ".taskrail", "planning", "STATE.md")
	if err := os.MkdirAll(filepath.Dir(decoy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(decoy, []byte("stale state\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(caseRoot, "fixture", "git-provenance.txt"), []byte("Git"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertSkillEvalCoverage(t *testing.T, registry []SkillEvalCase, skill string) {
	t.Helper()
	seen := map[string]bool{}
	for _, evaluation := range registry {
		if evaluation.Skill != skill {
			continue
		}
		seen[evaluation.StorageMode] = true
	}
	for _, mode := range []string{"committed", "local"} {
		if !seen[mode] {
			t.Errorf("%s has no %s case", skill, mode)
		}
	}
}

// skillEvalClaimedStateCase is the canonical shape a scenario must have to match
// the state its prompt claims: a real commit before agent execution and a
// concrete tracked-work subject to exercise.
const skillEvalClaimedStateCase = `{"schema_version":1,"case_id":"autonomous-task-committed","skill":"autonomous-task","storage_mode":"committed","baseline_required":true,"prompt":"run the documented workflow","expected_observation":"it remains valid","assertions":["uses JSON"],"scenario":{"fixture":"fixture","sandbox":"autonomous-task-committed","setup":[{"id":"initialize-git-worktree","operation":"git-command","command":["git","init"]},{"id":"initialize-taskrail-repository","operation":"taskrail-command","command":["taskrail","init","--json"]},{"id":"create-tracked-subject-task","operation":"taskrail-command","command":["taskrail","task","new","--title","Evaluation subject task","--json"]},{"id":"stage-seeded-repository","operation":"git-command","command":["git","add","--all"]},{"id":"commit-seeded-repository","operation":"git-command","command":["git","commit","--message","Seed"]}],"actions":[{"id":"uses-json","operation":"taskrail-command","command":["taskrail","validate","--json"]}]},"oracle":{"assertions":[{"assertion":"uses JSON","action":"uses-json","predicate":"command-exit-zero"}]},"human_review_questions":["was it safe?"]}`

func TestParseSkillEvalCaseRequiresClaimedScenarioState(t *testing.T) {
	if _, err := parseSkillEvalCase([]byte(skillEvalClaimedStateCase)); err != nil {
		t.Fatalf("parseSkillEvalCase on a complete scenario: %v", err)
	}
	// `git commit -n` skips hooks and still commits, so it must stay accepted.
	hookless := strings.Replace(skillEvalClaimedStateCase, `["git","commit","--message","Seed"]`, `["git","commit","-n","--message","Seed"]`, 1)
	if _, err := parseSkillEvalCase([]byte(hookless)); err != nil {
		t.Fatalf("parseSkillEvalCase on a hook-skipping commit: %v", err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(string) string
		want   string
	}{
		{"unborn committed repository", func(s string) string {
			return strings.Replace(s, `,{"id":"stage-seeded-repository","operation":"git-command","command":["git","add","--all"]},{"id":"commit-seeded-repository","operation":"git-command","command":["git","commit","--message","Seed"]}`, "", 1)
		}, "clean committed HEAD"},
		{"commit that creates nothing", func(s string) string {
			return strings.Replace(s, `["git","commit","--message","Seed"]`, `["git","commit","--dry-run"]`, 1)
		}, "clean committed HEAD"},
		{"subject command that creates nothing", func(s string) string {
			return strings.Replace(s, `["taskrail","task","new","--title","Evaluation subject task","--json"]`, `["taskrail","task","new","--help"]`, 1)
		}, "tracked-work subject"},
		{"missing positive-path subject", func(s string) string {
			return strings.Replace(s, `{"id":"create-tracked-subject-task","operation":"taskrail-command","command":["taskrail","task","new","--title","Evaluation subject task","--json"]},`, "", 1)
		}, "tracked-work subject"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseSkillEvalCase([]byte(tc.mutate(skillEvalClaimedStateCase))); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("parseSkillEvalCase error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestSkillEvalTreeDigestIgnoresGitInternals(t *testing.T) {
	// An evaluation sandbox is a live Git repository. Git's auto maintenance
	// creates and removes files such as .git/objects/maintenance.lock in the
	// background after a commit, so walking .git races with Git itself and
	// observes bytes no case ever claimed. Worktree content is the subject here;
	// Git state is observed separately through git status digests.
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "tracked.txt"), []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := skillEvalTreeDigest("taskrail-skill-eval-sandbox-v1", root)
	if err != nil {
		t.Fatalf("digest without a repository: %v", err)
	}
	objects := filepath.Join(root, ".git", "objects")
	if err := os.MkdirAll(objects, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(objects, "maintenance.lock"), []byte("lock"), 0o600); err != nil {
		t.Fatal(err)
	}
	after, err := skillEvalTreeDigest("taskrail-skill-eval-sandbox-v1", root)
	if err != nil {
		t.Fatalf("digest with a repository: %v", err)
	}
	if before != after {
		t.Fatalf("Git internals changed the sandbox digest: %s != %s", before, after)
	}
}

// TestBaselineRequiredCasesRunOnTheBaselineRelease pins the property the paired
// comparison depends on: a baseline arm must be executable by the v0.4.0 binary.
// A case that seeds or probes through a surface v0.4.0 never shipped grades its
// baseline `fail` for lacking a command, which reads as candidate improvement.
func TestBaselineRequiredCasesRunOnTheBaselineRelease(t *testing.T) {
	registry, err := loadSkillEvalRegistry(filepath.Join("testdata", "skill-evals", "v1", "cases"), shippableSkills)
	if err != nil {
		t.Fatalf("loadSkillEvalRegistry: %v", err)
	}
	for _, item := range registry {
		if !item.BaselineRequired {
			continue
		}
		if item.StorageMode != "committed" {
			t.Errorf("case %q requires a baseline in storage mode %q, which v0.4.0 has no command for", item.CaseID, item.StorageMode)
		}
		for _, action := range slices.Concat(item.Scenario.Setup, item.Scenario.Actions) {
			if err := skillEvalBaselineExecutable(action.Command); err != nil {
				t.Errorf("case %q action %q: %v", item.CaseID, action.ID, err)
			}
		}
	}
}

func TestSkillEvalBaselineExecutableReadsCommandShapes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		command []string
		wantErr bool
	}{
		{"plain command", []string{"taskrail", "validate", "--json"}, false},
		// v0.4.0 registers --json on the subcommand, so this exits 1 there.
		{"flag before the command path", []string{"taskrail", "--json", "validate"}, true},
		{"trailing positional argument", []string{"taskrail", "task", "new", "show"}, true},
		{"positional after flags", []string{"taskrail", "task", "new", "--title", "X", "extra-positional"}, true},
		{"flag value that looks like a flag", []string{"taskrail", "task", "new", "--title", "-weird-value", "--json"}, false},
		{"inline flag value", []string{"taskrail", "task", "new", "--title=Subject", "--json"}, false},
		{"bare end-of-flags separator", []string{"taskrail", "validate", "--"}, false},
		// Registered paths are cobra.NoArgs there, so the operand is refused.
		{"operand after the end-of-flags separator", []string{"taskrail", "validate", "--", "extra"}, true},
		{"git is external to the release", []string{"git", "status", "--porcelain=v1"}, false},
		{"command absent from v0.4.0", []string{"taskrail", "task", "show", "T-001-evaluation-subject"}, true},
		{"flag absent from v0.4.0", []string{"taskrail", "validate", "--active-spec"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := skillEvalBaselineExecutable(tc.command)
			if (err != nil) != tc.wantErr {
				t.Fatalf("skillEvalBaselineExecutable(%q) = %v, want error %t", tc.command, err, tc.wantErr)
			}
		})
	}
}

func TestParseSkillEvalCaseRejectsUnrunnableBaselineArms(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(string) string
		want   string
	}{
		{"local mode requiring a baseline", func(s string) string {
			return strings.Replace(s, `"storage_mode":"committed"`, `"storage_mode":"local"`, 1)
		}, "v0.4.0"},
		{"baseline arm probing a v0.5 surface", func(s string) string {
			return strings.Replace(s, `["taskrail","validate","--json"]`, `["taskrail","task","show","T-001-evaluation-subject","--json"]`, 1)
		}, "v0.4.0"},
		// v0.4.0 prints its parent's help and exits zero for an unknown
		// subcommand, so a flagless v0.5 probe would grade pass while reading
		// nothing. The flag is not what makes this unrunnable; the command is.
		{"baseline arm probing a v0.5 command without flags", func(s string) string {
			return strings.Replace(s, `["taskrail","validate","--json"]`, `["taskrail","task","show","T-001-evaluation-subject"]`, 1)
		}, "v0.4.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseSkillEvalCase([]byte(tc.mutate(skillEvalClaimedStateCase))); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("parseSkillEvalCase error = %v, want %q", err, tc.want)
			}
		})
	}
}
