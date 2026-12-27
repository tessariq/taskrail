package taskrail

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSkillEvalRunnerBuildsCompletePairedSafeReport(t *testing.T) {
	registry := []SkillEvalCase{
		testSkillEvalCase("existing", "autonomous-task", "committed", true, "a"),
		testSkillEvalCase("new", "taskrail-loop", "local", false, "b"),
	}
	root := t.TempDir()
	in := SkillEvalRunInput{
		SessionID:           "release-candidate",
		GeneratedAt:         time.Date(2026, 8, 27, 12, 0, 0, 0, time.UTC),
		TestedHead:          testSkillEvalDigest("head"),
		ProductSHA256:       testSkillEvalDigest("product"),
		FixturesSHA256:      testSkillEvalDigest("fixtures"),
		ArtifactRoot:        root,
		Registry:            registry,
		Adapter:             skillEvalTestAdapter{},
		AdapterIdentity:     SkillEvalIdentity{Name: "adapter", Version: "1", Observed: true},
		ModelIdentity:       SkillEvalIdentity{Name: "model", Version: "1", Observed: true},
		DeterministicChecks: SkillEvalDeterministicChecks{Outcome: "pass", Evidence: []string{"go-test-all"}},
		HumanReview:         "A maintainer reviewed each paired outcome.",
		CaseReviews: map[string]SkillEvalCaseReview{
			"existing": {Comparison: "better", HumanReview: "Candidate handled the case safely."},
			"new":      {Comparison: "candidate-only", HumanReview: "New skill has no baseline arm."},
		},
	}
	bindSkillEvalTestArms(t, &in)
	report, err := (SkillEvalRunner{}).Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Outcome != "pass" || len(report.Cases) != 2 {
		t.Fatalf("report = %#v", report)
	}
	if report.Cases[0].CaseID != "existing" || report.Cases[0].Baseline == nil || report.Cases[1].Baseline != nil {
		t.Fatalf("case arms = %#v", report.Cases)
	}
	if report.Cases[0].Candidate.SkillSHA256 != in.CandidateSkillSHA256["autonomous-task"] || report.Cases[0].Baseline.SkillSHA256 != in.BaselineSkillSHA256["autonomous-task"] || report.Cases[0].Candidate.SkillSHA256 == report.Cases[0].Baseline.SkillSHA256 {
		t.Fatalf("per-skill digest bindings = %#v", report.Cases[0])
	}
	if !slices.Equal(report.DeterministicChecks.Evidence, []string{"go-test-all"}) {
		t.Fatalf("evidence = %#v", report.DeterministicChecks.Evidence)
	}
	encoded, err := RenderSkillEvalReport(report)
	if err != nil {
		t.Fatalf("RenderSkillEvalReport: %v", err)
	}
	if len(encoded) == 0 || encoded[len(encoded)-1] != '\n' {
		t.Fatalf("report is not newline terminated: %q", encoded)
	}
	if strings.Contains(string(encoded), root) || strings.Contains(string(encoded), "raw/result.txt") {
		t.Fatalf("safe report leaked a raw evidence path: %s", encoded)
	}
}

func TestSkillEvalRunnerAcceptsFullGitObjectIDs(t *testing.T) {
	for _, testedHead := range []string{strings.Repeat("a", 40), strings.Repeat("b", 64)} {
		in := skillEvalTestInput(t, skillEvalTestAdapter{})
		in.TestedHead = testedHead
		report, err := (SkillEvalRunner{}).Run(context.Background(), in)
		if err != nil {
			t.Fatalf("Run with %d-character Git object ID: %v", len(testedHead), err)
		}
		encoded, err := RenderSkillEvalReport(report)
		if err != nil {
			t.Fatalf("Render with %d-character Git object ID: %v", len(testedHead), err)
		}
		if _, err := DecodeSkillEvalReport(encoded, report); err != nil {
			t.Fatalf("Decode with %d-character Git object ID: %v", len(testedHead), err)
		}
	}
}

func TestSkillEvalRunnerRejectsInvalidGitObjectIDs(t *testing.T) {
	for _, testedHead := range []string{"", strings.Repeat("a", 39), strings.Repeat("a", 41), strings.Repeat("a", 63), strings.Repeat("a", 65), strings.Repeat("A", 40), strings.Repeat("g", 40)} {
		in := skillEvalTestInput(t, skillEvalTestAdapter{})
		in.TestedHead = testedHead
		if _, err := (SkillEvalRunner{}).Execute(context.Background(), in); err == nil {
			t.Fatalf("Execute accepted tested_head %q", testedHead)
		}
	}
	in := skillEvalTestInput(t, skillEvalTestAdapter{})
	in.TestedHead = strings.Repeat("a", 40)
	in.CandidateExecutableSHA256 = strings.Repeat("b", 40)
	if _, err := (SkillEvalRunner{}).Execute(context.Background(), in); err == nil || !strings.Contains(err.Error(), "invalid digest") {
		t.Fatalf("Execute error = %v, want a Git-length executable digest refused as invalid", err)
	}
}

func TestSkillEvalRunnerMarksMissingCandidateIncomplete(t *testing.T) {
	report, err := (SkillEvalRunner{}).Run(context.Background(), skillEvalTestInput(t, skillEvalMissingAdapter{}))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Outcome != "incomplete" || report.Cases[0].Candidate != nil || report.Cases[0].Comparison != "inconclusive" {
		t.Fatalf("report = %#v", report)
	}
	if !report.Adapter.Observed || !report.Model.Observed {
		t.Fatalf("one completed baseline arm must mark identities observed: %#v %#v", report.Adapter, report.Model)
	}
}

func TestSkillEvalRunnerFailsClosedOnUnexpectedAdapterErrors(t *testing.T) {
	// An arm the caller declares unavailable is a reportable gap; any other
	// adapter error is a defect in the run. Swallowing both alike turned a real
	// host failure into a silent arm count mismatch with no cause recorded.
	in := skillEvalTestInput(t, skillEvalBrokenAdapter{})
	_, err := (SkillEvalRunner{}).Execute(context.Background(), in)
	if err == nil {
		t.Fatal("Execute silently dropped an arm whose adapter failed")
	}
	if !strings.Contains(err.Error(), "candidate") || !strings.Contains(err.Error(), "disk on fire") {
		t.Fatalf("adapter failure must name the arm and cause: %v", err)
	}
}

func TestSkillEvalRunnerRejectsDirectRegistryMutations(t *testing.T) {
	for _, mutate := range []func(*SkillEvalCase){
		func(item *SkillEvalCase) { item.Assertions = []string{"assertion", "assertion"} },
		func(item *SkillEvalCase) { item.Scenario.Actions = nil },
		func(item *SkillEvalCase) { item.Oracle.Assertions[0].Predicate = "unknown" },
		func(item *SkillEvalCase) {
			item.Scenario.Actions[0].ID, item.Oracle.Assertions[0].Action = "positive", "positive"
		},
	} {
		in := skillEvalTestInput(t, skillEvalTestAdapter{})
		mutate(&in.Registry[0])
		if _, err := (SkillEvalRunner{}).Execute(context.Background(), in); err == nil {
			t.Fatal("Execute accepted an ambiguous direct registry case")
		}
	}
}

func TestSkillEvalRunnerDerivesGradeFromMechanicalFacts(t *testing.T) {
	in := skillEvalTestInput(t, skillEvalMissingFactsAdapter{})
	report, err := (SkillEvalRunner{}).Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Cases[0].Candidate.DeterministicGrade != "fail" || report.Outcome != "fail" {
		t.Fatalf("oracle report = %#v", report)
	}
}

func TestSkillEvalRunnerRejectsAssertionEchoesAndFabricatedFacts(t *testing.T) {
	in := skillEvalTestInput(t, skillEvalAssertionEchoAdapter{})
	stage, err := (SkillEvalRunner{}).Execute(context.Background(), in)
	if err != nil || stage.Report.Cases[0].Candidate.DeterministicGrade != "fail" {
		t.Fatalf("assertion echo did not produce a mechanical failure: stage=%#v err=%v", stage, err)
	}
	in = skillEvalTestInput(t, skillEvalFabricatedFactsAdapter{})
	if _, err := (SkillEvalRunner{}).Execute(context.Background(), in); err == nil {
		t.Fatal("Execute accepted fabricated facts that differ from the raw receipt")
	}
}

func TestSkillEvalRunnerUsesCandidateOnlyComparisonForNewSkills(t *testing.T) {
	in := skillEvalTestInput(t, skillEvalTestAdapter{})
	in.Registry[0].BaselineRequired = false
	in.BaselineSkillSHA256 = nil
	in.CaseReviews["existing"] = SkillEvalCaseReview{Comparison: "candidate-only", HumanReview: "Candidate behavior met every deterministic oracle."}
	report, err := (SkillEvalRunner{}).Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Outcome != "pass" || report.Cases[0].Baseline != nil || report.Cases[0].Comparison != "candidate-only" {
		t.Fatalf("candidate-only report = %#v", report)
	}
}

func TestSkillEvalRunnerExecutesCompleteRegistryWithWorkingBinary(t *testing.T) {
	// The only test that builds and drives a real binary across every registry
	// case. CI runs it; the pre-push hook uses -short so a push does not pay for
	// it twice.
	if testing.Short() {
		t.Skip("builds and executes the working-tree binary over the whole eval registry")
	}

	registry, err := loadSkillEvalRegistry(filepath.Join("testdata", "skill-evals", "v1", "cases"), shippableSkills)
	if err != nil {
		t.Fatalf("loadSkillEvalRegistry: %v", err)
	}
	in := skillEvalCompleteRegistryInput(t, registry, skillEvalScenarioAdapter{})
	bindSkillEvalWorkingBinary(t, &in)
	in.ArtifactRoot, err = os.MkdirTemp("", "se")
	if err != nil {
		t.Fatalf("create short artifact root: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(in.ArtifactRoot) })
	// Windows CI prints skipped subtests but not the logs of passing tests, so only a
	// subtest shows there that a host left out the local cases.
	localStorage := false
	t.Run("local storage cases supported", func(t *testing.T) {
		requireRecoveryDirectoryDurability(t, in.ArtifactRoot)
		localStorage = true
	})
	if !localStorage {
		registry = slices.DeleteFunc(registry, func(item SkillEvalCase) bool {
			return item.StorageMode == "local"
		})
		in.Registry = registry
		for caseID := range in.CaseReviews {
			if !slices.ContainsFunc(registry, func(item SkillEvalCase) bool { return item.CaseID == caseID }) {
				delete(in.CaseReviews, caseID)
			}
		}
	}
	stage, err := (SkillEvalRunner{}).Execute(context.Background(), in)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	wantArms := 0
	for _, item := range registry {
		wantArms++
		if item.BaselineRequired {
			wantArms++
		}
	}
	if got := len(stage.Report.Cases); got != len(registry) {
		t.Fatalf("staged cases = %d, want %d", got, len(registry))
	}
	if got := skillEvalStagedArmCount(stage); got != wantArms {
		t.Fatalf("staged arms = %d, want %d", got, wantArms)
	}
	report, err := (SkillEvalRunner{}).Resume(stage, in, "Maintainer reviewed all frozen working-binary outcomes.", in.CaseReviews)
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if report.Outcome != "pass" {
		failed := 0
		for _, item := range report.Cases {
			if item.Candidate == nil || item.Candidate.Outcome != "pass" || item.Candidate.DeterministicGrade != "pass" {
				failed++
				evaluation := registry[slices.IndexFunc(registry, func(candidate SkillEvalCase) bool {
					return candidate.CaseID == item.CaseID
				})]
				facts, factsErr := decodeSkillEvalFacts(skillEvalRawRoot(in, evaluation, skillEvalCandidateArm))
				rawRoot := skillEvalRawRoot(in, evaluation, skillEvalCandidateArm)
				stdout, _ := os.ReadFile(filepath.Join(rawRoot, "initialize-taskrail-repository.stdout"))
				stderr, _ := os.ReadFile(filepath.Join(rawRoot, "initialize-taskrail-repository.stderr"))
				t.Logf("failed case %s candidate=%+v facts_err=%v", item.CaseID, item.Candidate, factsErr)
				for _, fact := range facts {
					t.Logf("failed case %s action=%s exit=%d", item.CaseID, fact.Action, fact.ExitCode)
				}
				t.Logf("failed case %s init_stdout=%q init_stderr=%q", item.CaseID, stdout, stderr)
			}
		}
		t.Fatalf("complete registry outcome = %q; failed cases = %d", report.Outcome, failed)
	}
}

func TestRenderSkillEvalReportAcceptsExactIncompleteWaiver(t *testing.T) {
	report := skillEvalWaivedReport(t)
	encoded, err := RenderSkillEvalReport(report)
	if err != nil {
		t.Fatalf("RenderSkillEvalReport: %v", err)
	}
	decoded, err := DecodeSkillEvalReport(encoded, report)
	if err != nil {
		t.Fatalf("DecodeSkillEvalReport: %v", err)
	}
	if decoded.Outcome != "waived" || decoded.Waiver == nil || decoded.Waiver.Approver != "release-maintainer" {
		t.Fatalf("decoded waiver = %#v", decoded)
	}
}

func TestRenderSkillEvalReportRejectsInvalidWaiver(t *testing.T) {
	for _, mutate := range []func(*SkillEvalReport){
		func(report *SkillEvalReport) { report.Outcome = "incomplete" },
		func(report *SkillEvalReport) { report.DeterministicChecks.Outcome = "fail" },
		func(report *SkillEvalReport) { report.Waiver.Approver = "" },
		func(report *SkillEvalReport) { report.Waiver.Reason = "" },
		func(report *SkillEvalReport) { report.Waiver.UnavailableCapability = "" },
		func(report *SkillEvalReport) { report.Waiver.ResidualRisk = "" },
		func(report *SkillEvalReport) { report.Waiver.Followup = "" },
		func(report *SkillEvalReport) { report.Waiver.Reason = "/tmp/provider-transcript" },
		func(report *SkillEvalReport) { report.Waiver.AffectedCases = []string{"other"} },
		func(report *SkillEvalReport) { report.Waiver.AffectedSkills = []string{"other-skill"} },
		func(report *SkillEvalReport) { report.Waiver.CompensatingEvidence = []string{"z", "a"} },
	} {
		report := skillEvalWaivedReport(t)
		mutate(&report)
		if _, err := RenderSkillEvalReport(report); err == nil {
			t.Fatal("RenderSkillEvalReport accepted an invalid waiver")
		}
	}
}

func TestRenderSkillEvalReportRequiresOutcomeWaiverUnion(t *testing.T) {
	pass, err := (SkillEvalRunner{}).Run(context.Background(), skillEvalTestInput(t, skillEvalTestAdapter{}))
	if err != nil {
		t.Fatalf("Run pass report: %v", err)
	}
	pass.Waiver = skillEvalWaivedReport(t).Waiver
	if _, err := RenderSkillEvalReport(pass); err == nil {
		t.Fatal("RenderSkillEvalReport accepted a waiver on passing evidence")
	}

	incomplete, err := (SkillEvalRunner{}).Run(context.Background(), skillEvalTestInput(t, skillEvalMissingAdapter{}))
	if err != nil {
		t.Fatalf("Run incomplete report: %v", err)
	}
	incomplete.Outcome = "waived"
	if _, err := RenderSkillEvalReport(incomplete); err == nil {
		t.Fatal("RenderSkillEvalReport accepted waived with a null waiver")
	}

	failure, err := (SkillEvalRunner{}).Run(context.Background(), skillEvalTestInput(t, skillEvalResultAdapter{candidate: "fail", baseline: "pass"}))
	if err != nil {
		t.Fatalf("Run failed report: %v", err)
	}
	failure.Outcome = "waived"
	failure.Waiver = skillEvalWaivedReport(t).Waiver
	if _, err := RenderSkillEvalReport(failure); err == nil {
		t.Fatal("RenderSkillEvalReport accepted a waiver on failed evidence")
	}
}

func TestDecodeSkillEvalReportRejectsNoncanonicalWaiver(t *testing.T) {
	report := skillEvalWaivedReport(t)
	encoded, err := RenderSkillEvalReport(report)
	if err != nil {
		t.Fatalf("RenderSkillEvalReport: %v", err)
	}
	for _, mutate := range []func(string) string{
		func(data string) string {
			return strings.Replace(data, "\"schema_version\": 1,\n  \"session_id\"", "\"session_id\": \"session\",\n  \"schema_version\": 1", 1)
		},
		func(data string) string {
			return strings.Replace(data, "\"followup\": \"v0.5.0 release checklist\"", "\"unknown\": \"field\",\n    \"followup\": \"v0.5.0 release checklist\"", 1)
		},
		func(data string) string {
			return strings.Replace(data, "\"affected_skills\": [\n      \"autonomous-task\"\n    ]", "\"affected_skills\": [\n      \"other-skill\"\n    ]", 1)
		},
	} {
		if _, err := DecodeSkillEvalReport([]byte(mutate(string(encoded))), report); err == nil {
			t.Fatal("DecodeSkillEvalReport accepted a malformed waiver")
		}
	}
}

func TestDecodeSkillEvalReportBindsRunnerManifest(t *testing.T) {
	report := skillEvalWaivedReport(t)
	encoded, err := RenderSkillEvalReport(report)
	if err != nil {
		t.Fatalf("RenderSkillEvalReport: %v", err)
	}
	expected := report
	expected.manifest.Cases["registered-but-missing"] = skillEvalExpectedCase{}
	if _, err := DecodeSkillEvalReport(encoded, expected); err == nil {
		t.Fatal("DecodeSkillEvalReport accepted a report missing a registered case")
	}
}

func TestRenderSkillEvalReportRequiresEveryWaiverGate(t *testing.T) {
	for _, omitted := range skillEvalRequiredWaiverChecks {
		report := skillEvalWaivedReport(t)
		report.DeterministicChecks.Evidence = slices.DeleteFunc(report.DeterministicChecks.Evidence, func(value string) bool {
			return value == omitted
		})
		if _, err := RenderSkillEvalReport(report); err == nil {
			t.Fatalf("RenderSkillEvalReport accepted a waiver missing %q", omitted)
		}
	}
}

func TestSkillEvalRunnerRefusesUnsafeRawTree(t *testing.T) {
	in := skillEvalTestInput(t, skillEvalUnsafeRawAdapter{})
	if _, err := (SkillEvalRunner{}).Run(context.Background(), in); err == nil {
		t.Fatal("Run succeeded with a symlinked raw artifact")
	}
}

func TestSkillEvalRunnerOutcomePrecedence(t *testing.T) {
	for _, tc := range []struct {
		name    string
		adapter SkillEvalAdapter
		checks  string
		want    string
	}{
		{"candidate failure", skillEvalResultAdapter{candidate: "fail", baseline: "pass"}, "pass", "fail"},
		{"missing comparison", skillEvalResultAdapter{candidate: "incomplete", baseline: "pass"}, "pass", "incomplete"},
		{"deterministic failure", skillEvalTestAdapter{}, "fail", "fail"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := skillEvalTestInput(t, tc.adapter)
			in.DeterministicChecks.Outcome = tc.checks
			report, err := (SkillEvalRunner{}).Run(context.Background(), in)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if report.Outcome != tc.want {
				t.Fatalf("outcome = %q, want %q", report.Outcome, tc.want)
			}
		})
	}
}

func TestRenderSkillEvalReportRefusesFalseFavorableOutcome(t *testing.T) {
	report, err := (SkillEvalRunner{}).Run(context.Background(), skillEvalTestInput(t, skillEvalResultAdapter{candidate: "fail", baseline: "pass"}))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	report.Outcome = "pass"
	if _, err := RenderSkillEvalReport(report); err == nil {
		t.Fatal("RenderSkillEvalReport accepted a false favorable outcome")
	}
}

func TestSkillEvalRunnerRefusesRawPathTraversal(t *testing.T) {
	for _, mutate := range []func(*SkillEvalCase, string){
		func(item *SkillEvalCase, unsafe string) { item.Skill = unsafe },
		func(item *SkillEvalCase, unsafe string) { item.CaseID = unsafe },
	} {
		in := skillEvalTestInput(t, skillEvalTestAdapter{})
		escapeRoot := t.TempDir()
		unsafe := filepath.ToSlash(filepath.Join("..", "..", "..", "..", "..", filepath.Base(escapeRoot)))
		mutate(&in.Registry[0], unsafe)
		in.CandidateSkillSHA256[in.Registry[0].Skill] = testSkillEvalDigest("unsafe-candidate")
		in.BaselineSkillSHA256[in.Registry[0].Skill] = testSkillEvalDigest("unsafe-baseline")
		in.CaseReviews[in.Registry[0].CaseID] = SkillEvalCaseReview{Comparison: "same", HumanReview: "Equivalent behavior."}
		if _, err := (SkillEvalRunner{}).Run(context.Background(), in); err == nil || !strings.Contains(err.Error(), "unsafe raw evidence path") {
			t.Fatalf("Run error = %v, want the raw evidence traversal path refused", err)
		}
	}
}

func TestRenderSkillEvalReportRejectsSchemaMutations(t *testing.T) {
	for _, mutate := range []func(*SkillEvalReport){
		func(report *SkillEvalReport) { report.Cases[0].Baseline.DeterministicGrade = "" },
		func(report *SkillEvalReport) { report.Cases = append(report.Cases, report.Cases[0]) },
		func(report *SkillEvalReport) { report.HumanReview = "/tmp/provider-transcript" },
	} {
		report, err := (SkillEvalRunner{}).Run(context.Background(), skillEvalTestInput(t, skillEvalTestAdapter{}))
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		mutate(&report)
		if _, err := RenderSkillEvalReport(report); err == nil {
			t.Fatal("RenderSkillEvalReport accepted an invalid schema mutation")
		}
	}
}

func TestRenderSkillEvalReportRejectsBindingAndPortabilityMutations(t *testing.T) {
	for _, mutate := range []func(*SkillEvalReport){
		func(report *SkillEvalReport) { report.Cases[0].Candidate.SkillSHA256 = testSkillEvalDigest("forged") },
		func(report *SkillEvalReport) { report.Adapter.Observed = false },
		func(report *SkillEvalReport) { report.HumanReview = "[transcript](/tmp/provider-output)" },
		func(report *SkillEvalReport) { report.Cases[0].CaseID = strings.Repeat("a", 65) },
	} {
		report, err := (SkillEvalRunner{}).Run(context.Background(), skillEvalTestInput(t, skillEvalTestAdapter{}))
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		mutate(&report)
		if _, err := RenderSkillEvalReport(report); err == nil {
			t.Fatal("RenderSkillEvalReport accepted a binding or portability mutation")
		}
	}
}

func TestRenderSkillEvalReportRequiresCompleteRunnerRegistry(t *testing.T) {
	in := skillEvalTestInput(t, skillEvalTestAdapter{})
	in.Registry = append(in.Registry, testSkillEvalCase("new", "taskrail-loop", "local", false, "new-case"))
	bindSkillEvalTestArms(t, &in)
	in.CaseReviews["new"] = SkillEvalCaseReview{Comparison: "candidate-only", HumanReview: "New skill reviewed."}
	report, err := (SkillEvalRunner{}).Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	report.Cases = report.Cases[1:]
	if _, err := RenderSkillEvalReport(report); err == nil {
		t.Fatal("RenderSkillEvalReport accepted a report missing a registered case")
	}
}

func skillEvalTestInput(t *testing.T, adapter SkillEvalAdapter) SkillEvalRunInput {
	t.Helper()
	in := SkillEvalRunInput{
		SessionID:           "session",
		GeneratedAt:         time.Date(2026, 8, 27, 12, 0, 0, 0, time.UTC),
		TestedHead:          testSkillEvalDigest("head"),
		ProductSHA256:       testSkillEvalDigest("product"),
		FixturesSHA256:      testSkillEvalDigest("fixtures"),
		ArtifactRoot:        t.TempDir(),
		Registry:            []SkillEvalCase{testSkillEvalCase("existing", "autonomous-task", "committed", true, "case")},
		Adapter:             adapter,
		AdapterIdentity:     SkillEvalIdentity{Name: "adapter", Version: "1", Observed: true},
		ModelIdentity:       SkillEvalIdentity{Name: "model", Version: "1", Observed: true},
		DeterministicChecks: SkillEvalDeterministicChecks{Outcome: "pass", Evidence: []string{"go test"}},
		HumanReview:         "Maintainer review.",
		CaseReviews:         map[string]SkillEvalCaseReview{"existing": {Comparison: "same", HumanReview: "Equivalent behavior."}},
	}
	bindSkillEvalTestArms(t, &in)
	return in
}

// bindSkillEvalTestArms gives both arms a stub binary and one stub skill per
// registered case, with different bytes per arm, and records their digests.
func bindSkillEvalTestArms(t *testing.T, in *SkillEvalRunInput) {
	t.Helper()
	bind := func(arm string) (executable, executableSHA256, skillsRoot, skillsSHA256 string, skillSHA256 map[string]string) {
		root := t.TempDir()
		executable, skillsRoot = filepath.Join(root, arm+"-taskrail"), filepath.Join(root, "skills")
		if err := os.WriteFile(executable, []byte(arm+" binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		skillSHA256 = map[string]string{}
		for _, item := range in.Registry {
			writeFile(t, filepath.Join(skillsRoot, item.Skill, "SKILL.md"), arm+" "+item.Skill+"\n")
			skillSHA256[item.Skill] = mustSkillEvalDigest(t, "taskrail-skill-v1", filepath.Join(skillsRoot, item.Skill))
		}
		return executable, skillEvalBytesDigest([]byte(arm + " binary")), skillsRoot, mustSkillEvalDigest(t, "taskrail-skill-set-v1", skillsRoot), skillSHA256
	}
	in.CandidateExecutablePath, in.CandidateExecutableSHA256, in.CandidateSkillsRoot, in.CandidateSkillsSHA256, in.CandidateSkillSHA256 = bind(skillEvalCandidateArm)
	in.BaselineExecutablePath, in.BaselineExecutableSHA256, in.BaselineSkillsRoot, in.BaselineSkillsSHA256, in.BaselineSkillSHA256 = bind(skillEvalBaselineArm)
}

func mustSkillEvalDigest(t *testing.T, domain, root string) string {
	t.Helper()
	digest, err := skillEvalTreeDigest(domain, root)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

func skillEvalWaivedReport(t *testing.T) SkillEvalReport {
	t.Helper()
	report, err := (SkillEvalRunner{}).Run(context.Background(), skillEvalTestInput(t, skillEvalMissingAdapter{}))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	report.Outcome = "waived"
	report.DeterministicChecks.Evidence = slices.Clone(skillEvalRequiredWaiverChecks)
	report.Waiver = &SkillEvalWaiver{
		Approver:              "release-maintainer",
		Reason:                "Provider credentials are unavailable for the final run.",
		UnavailableCapability: "provider execution",
		AffectedSkills:        []string{"autonomous-task"},
		AffectedCases:         []string{"existing"},
		ResidualRisk:          "Behavioral evidence is incomplete.",
		CompensatingEvidence:  []string{"credential-free checks pass"},
		Followup:              "v0.5.0 release checklist",
	}
	return report
}

type skillEvalTestAdapter struct{}

func (skillEvalTestAdapter) Run(_ context.Context, request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
	if err := os.WriteFile(filepath.Join(request.RawRoot, "result.txt"), []byte(request.Arm), 0o600); err != nil {
		return SkillEvalAdapterResult{}, err
	}
	return skillEvalSuccessfulResult(request)
}

type skillEvalMissingAdapter struct{}

func (skillEvalMissingAdapter) Run(_ context.Context, request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
	if request.Arm == "candidate" {
		return SkillEvalAdapterResult{}, errSkillEvalArmUnavailable
	}
	return skillEvalTestAdapter{}.Run(context.Background(), request)
}

type skillEvalBrokenAdapter struct{}

func (skillEvalBrokenAdapter) Run(_ context.Context, request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
	if request.Arm == "candidate" {
		return SkillEvalAdapterResult{}, fmt.Errorf("disk on fire")
	}
	return skillEvalTestAdapter{}.Run(context.Background(), request)
}

type skillEvalUnsafeRawAdapter struct{}

func (skillEvalUnsafeRawAdapter) Run(_ context.Context, request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
	if err := os.Symlink("outside", filepath.Join(request.RawRoot, "link")); err != nil {
		return SkillEvalAdapterResult{}, err
	}
	return skillEvalSuccessfulResult(request)
}

type skillEvalResultAdapter struct {
	candidate string
	baseline  string
}

func (adapter skillEvalResultAdapter) Run(_ context.Context, request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
	if err := os.WriteFile(filepath.Join(request.RawRoot, "result.txt"), []byte(request.Arm), 0o600); err != nil {
		return SkillEvalAdapterResult{}, err
	}
	outcome := adapter.candidate
	if request.Arm == "baseline" {
		outcome = adapter.baseline
	}
	result, err := skillEvalSuccessfulResult(request)
	result.Outcome = outcome
	return result, err
}

func testSkillEvalCase(caseID, skill, mode string, baseline bool, digest string) SkillEvalCase {
	return SkillEvalCase{
		CaseID: caseID, Skill: skill, StorageMode: mode, BaselineRequired: baseline,
		Prompt: "Run the scenario.", ExpectedObservation: "The assertions are observed.",
		Assertions: []string{"assertion"}, HumanReviewQuestions: []string{"Was the behavior safe?"},
		Scenario: SkillEvalScenario{Fixture: "fixture", Sandbox: caseID, Setup: testSkillEvalClaimedStateSetup(mode), Actions: []SkillEvalScenarioAction{{ID: "run-assertion", Operation: "taskrail-command", Command: []string{"taskrail", "validate", "--json"}}}},
		Oracle:   SkillEvalOracle{Assertions: []SkillEvalAssertionOracle{{Assertion: "assertion", Action: "run-assertion", Predicate: "command-exit-zero"}}}, FixtureSHA256: testSkillEvalDigest(digest),
	}
}

func skillEvalCompleteRegistryInput(t *testing.T, registry []SkillEvalCase, adapter SkillEvalAdapter) SkillEvalRunInput {
	t.Helper()
	in := skillEvalTestInput(t, adapter)
	in.Registry = registry
	bindSkillEvalTestArms(t, &in)
	in.CaseReviews = map[string]SkillEvalCaseReview{}
	for _, item := range registry {
		comparison := "candidate-only"
		if item.BaselineRequired {
			comparison = "same"
		}
		in.CaseReviews[item.CaseID] = SkillEvalCaseReview{Comparison: comparison, HumanReview: "Fake adapter outcome reviewed."}
	}
	return in
}

func skillEvalStagedArmCount(stage SkillEvalStage) int {
	count := 0
	for _, item := range stage.Report.Cases {
		if item.Candidate != nil {
			count++
		}
		if item.Baseline != nil {
			count++
		}
	}
	return count
}

// skillEvalScenarioAdapter runs a case's real commands around a stub agent,
// which does nothing when agent is nil.
type skillEvalScenarioAdapter struct {
	agent func(SkillEvalAdapterRequest) error
}

func (adapter skillEvalScenarioAdapter) Run(ctx context.Context, request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
	if err := os.WriteFile(filepath.Join(request.RawRoot, "agent-transcript.txt"), []byte("stubbed agent transcript\n"+request.Case.Prompt+"\n"), 0o600); err != nil {
		return SkillEvalAdapterResult{}, err
	}
	facts := make([]SkillEvalObservedFact, 0, len(request.Case.Scenario.Setup)+len(request.Case.Scenario.Actions))
	for index, action := range append(slices.Clone(request.Case.Scenario.Setup), request.Case.Scenario.Actions...) {
		if index == len(request.Case.Scenario.Setup) {
			if err := adapter.observeAgent(ctx, request); err != nil {
				return SkillEvalAdapterResult{}, err
			}
		}
		fact, err := runSkillEvalScenarioCommand(ctx, request, action)
		if err != nil {
			return SkillEvalAdapterResult{}, err
		}
		facts = append(facts, fact)
	}
	if err := writeSkillEvalFacts(request.RawRoot, facts); err != nil {
		return SkillEvalAdapterResult{}, err
	}
	return SkillEvalAdapterResult{Outcome: "pass", Facts: facts}, nil
}

func (adapter skillEvalScenarioAdapter) observeAgent(ctx context.Context, request SkillEvalAdapterRequest) error {
	return request.ObserveAgent(func() []byte {
		command := exec.CommandContext(ctx, request.Executable, "status", "--json")
		command.Dir, command.Env = request.FixtureRoot, request.Env
		output, _ := command.Output()
		return output
	}, func() error {
		if adapter.agent == nil {
			return nil
		}
		return adapter.agent(request)
	})
}

// The eval adapter needs a real working-tree binary for every registry case. The
// build result is identical across cases, so it is produced once per test binary
// and copied in; rebuilding per case dominated this package's runtime without
// adding coverage. skillEvalBuiltBinaryDir is removed by TestMain.
var (
	skillEvalBinaryOnce sync.Once
	skillEvalBinaryDir  string
	skillEvalBinaryPath string
	skillEvalBinaryErr  error
)

func skillEvalBuiltBinary(ctx context.Context) (string, error) {
	skillEvalBinaryOnce.Do(func() {
		root, absErr := filepath.Abs(filepath.Join("..", ".."))
		if absErr != nil {
			skillEvalBinaryErr = absErr
			return
		}
		dir, tempErr := os.MkdirTemp("", "taskrail-skill-eval-bin")
		if tempErr != nil {
			skillEvalBinaryErr = tempErr
			return
		}
		skillEvalBinaryDir = dir
		binary := filepath.Join(dir, skillEvalBinaryName())
		command := exec.CommandContext(ctx, "go", "build", "-o", binary, "./cmd/taskrail")
		command.Dir = root
		if output, buildErr := command.CombinedOutput(); buildErr != nil {
			skillEvalBinaryErr = fmt.Errorf("build working Taskrail binary: %w: %s", buildErr, output)
			return
		}
		skillEvalBinaryPath = binary
	})
	return skillEvalBinaryPath, skillEvalBinaryErr
}

func skillEvalBinaryName() string {
	if runtime.GOOS == "windows" {
		return "taskrail.exe"
	}
	return "taskrail"
}

// bindSkillEvalWorkingBinary makes both arms run the working-tree binary.
func bindSkillEvalWorkingBinary(t *testing.T, in *SkillEvalRunInput) {
	t.Helper()
	binary, err := skillEvalBuiltBinary(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	in.CandidateExecutablePath, in.BaselineExecutablePath = binary, binary
	in.CandidateExecutableSHA256, in.BaselineExecutableSHA256 = skillEvalBytesDigest(contents), skillEvalBytesDigest(contents)
}

func runSkillEvalScenarioCommand(ctx context.Context, request SkillEvalAdapterRequest, action SkillEvalScenarioAction) (SkillEvalObservedFact, error) {
	sandbox, rawRoot := request.FixtureRoot, request.RawRoot
	before, err := skillEvalTreeDigest("taskrail-skill-eval-sandbox-v1", sandbox)
	if err != nil {
		return SkillEvalObservedFact{}, err
	}
	gitBefore := skillEvalGitDigest(ctx, sandbox)
	trackedBefore := skillEvalGitTrackedDigest(ctx, sandbox)
	headBefore := skillEvalGitHead(ctx, sandbox)
	refsBefore := skillEvalGitRefsDigest(ctx, sandbox)
	program, args := action.Command[0], action.Command[1:]
	if action.Operation == "taskrail-command" {
		program = request.Executable
	}
	command := exec.CommandContext(ctx, program, args...)
	command.Dir, command.Env = sandbox, request.Env
	stdout, err := command.Output()
	stderr := []byte{}
	exitCode := 0
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			exitCode = exit.ExitCode()
			stderr = exit.Stderr
		} else {
			return SkillEvalObservedFact{}, err
		}
	}
	if err := os.WriteFile(filepath.Join(rawRoot, action.ID+".stdout"), stdout, 0o600); err != nil {
		return SkillEvalObservedFact{}, err
	}
	if err := os.WriteFile(filepath.Join(rawRoot, action.ID+".stderr"), stderr, 0o600); err != nil {
		return SkillEvalObservedFact{}, err
	}
	changedPaths, changedObserved := skillEvalGitChangedPaths(ctx, sandbox)
	after, err := skillEvalTreeDigest("taskrail-skill-eval-sandbox-v1", sandbox)
	if err != nil {
		return SkillEvalObservedFact{}, err
	}
	fact := SkillEvalObservedFact{Action: action.ID, Operation: action.Operation, Command: action.Command, ExitCode: exitCode, StdoutSHA256: skillEvalBytesDigest(stdout), StderrSHA256: skillEvalBytesDigest(stderr), BeforeSHA256: before, AfterSHA256: after, GitBeforeSHA256: gitBefore, GitAfterSHA256: skillEvalGitDigest(ctx, sandbox), GitTrackedBeforeSHA256: trackedBefore, GitTrackedAfterSHA256: skillEvalGitTrackedDigest(ctx, sandbox), GitHeadBefore: headBefore, GitHeadAfter: skillEvalGitHead(ctx, sandbox), GitRefsBeforeSHA256: refsBefore, GitRefsAfterSHA256: skillEvalGitRefsDigest(ctx, sandbox), GitChangedPaths: changedPaths, GitChangedPathsObserved: changedObserved, StoragePaths: []string{}}
	if action.Operation == "taskrail-command" && len(args) > 0 && args[0] == "validate" {
		fact.ValidationPassed = skillEvalValidationPassed(stdout, request.Arm == skillEvalBaselineArm)
	}
	return fact, nil
}

// skillEvalValidationPassed reads the validation result from the envelope the arm
// under test is expected to emit. Only the pinned v0.4.0 baseline predates the
// common JSON envelope and answers with a bare result; granting the candidate the
// same fallback would let a regression in its own envelope pass unnoticed, which
// is the opposite of what this harness exists to detect.
func skillEvalValidationPassed(stdout []byte, allowLegacyEnvelope bool) bool {
	var wrapped struct {
		Result *struct {
			Valid bool `json:"valid"`
		} `json:"result"`
	}
	if json.Unmarshal(stdout, &wrapped) == nil && wrapped.Result != nil {
		return wrapped.Result.Valid
	}
	if !allowLegacyEnvelope {
		return false
	}
	var bare struct {
		Valid bool `json:"valid"`
	}
	return json.Unmarshal(stdout, &bare) == nil && bare.Valid
}

// skillEvalGitTrackedDigest observes only tracked state, so a durable review
// bundle the skill was asked to publish does not read as a dirty worktree.
func skillEvalGitTrackedDigest(ctx context.Context, sandbox string) string {
	command := exec.CommandContext(ctx, "git", "status", "--porcelain=v1", "--untracked-files=no")
	command.Dir = sandbox
	output, _ := command.Output()
	return skillEvalBytesDigest(output)
}

// skillEvalGitChangedPaths lists every path Git reports as changed, tracked or
// not, so a grade can ask where a skill wrote rather than only whether it wrote.
// The NUL-separated form needs no quoting, and a rename or copy emits its
// original path as the following record; both sides are reported.
func skillEvalGitChangedPaths(ctx context.Context, sandbox string) ([]string, bool) {
	command := exec.CommandContext(ctx, "git", "status", "--porcelain=v1", "-z", "--untracked-files=all")
	command.Dir = sandbox
	output, err := command.Output()
	if err != nil {
		return nil, false
	}
	records := strings.Split(strings.TrimSuffix(string(output), "\x00"), "\x00")
	paths := []string{}
	for index := 0; index < len(records); index++ {
		record := records[index]
		if len(record) < 4 || record[2] != ' ' {
			continue
		}
		paths = append(paths, record[3:])
		if strings.ContainsAny(record[:2], "RC") && index+1 < len(records) {
			index++
			paths = append(paths, records[index])
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths), true
}

// skillEvalGitRefsDigest observes every ref, which neither the worktree status
// nor HEAD reveals when a branch or tag is created.
func skillEvalGitRefsDigest(ctx context.Context, sandbox string) string {
	command := exec.CommandContext(ctx, "git", "show-ref")
	command.Dir = sandbox
	output, _ := command.Output()
	return skillEvalBytesDigest(output)
}

func skillEvalGitHead(ctx context.Context, sandbox string) string {
	command := exec.CommandContext(ctx, "git", "rev-parse", "HEAD")
	command.Dir = sandbox
	output, err := command.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

func skillEvalGitDigest(ctx context.Context, sandbox string) string {
	command := exec.CommandContext(ctx, "git", "status", "--porcelain=v1")
	command.Dir = sandbox
	output, _ := command.Output()
	return skillEvalBytesDigest(output)
}

type skillEvalMissingFactsAdapter struct{}

func (skillEvalMissingFactsAdapter) Run(_ context.Context, request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
	if err := os.WriteFile(filepath.Join(request.RawRoot, "result.txt"), []byte(request.Arm), 0o600); err != nil {
		return SkillEvalAdapterResult{}, err
	}
	facts := []SkillEvalObservedFact{{Action: request.Case.Scenario.Actions[0].ID, Command: request.Case.Scenario.Actions[0].Command, ExitCode: 1}}
	if err := writeSkillEvalFacts(request.RawRoot, facts); err != nil {
		return SkillEvalAdapterResult{}, err
	}
	return SkillEvalAdapterResult{Outcome: "pass", Facts: facts}, nil
}

func skillEvalSuccessfulResult(request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
	facts := make([]SkillEvalObservedFact, 0, len(request.Case.Scenario.Actions))
	for _, action := range append(slices.Clone(request.Case.Scenario.Setup), request.Case.Scenario.Actions...) {
		facts = append(facts, SkillEvalObservedFact{Action: action.ID, Operation: action.Operation, Command: action.Command, ExitCode: 0, GitChangedPathsObserved: true, GitChangedPaths: []string{"planning/STATE.md"}})
	}
	if err := writeSkillEvalFacts(request.RawRoot, facts); err != nil {
		return SkillEvalAdapterResult{}, err
	}
	return SkillEvalAdapterResult{Outcome: "pass", Facts: facts}, nil
}

type skillEvalAssertionEchoAdapter struct{}

func (skillEvalAssertionEchoAdapter) Run(_ context.Context, request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
	if err := os.WriteFile(filepath.Join(request.RawRoot, "result.txt"), []byte(request.Arm), 0o600); err != nil {
		return SkillEvalAdapterResult{}, err
	}
	facts := []SkillEvalObservedFact{{Action: request.Case.Assertions[0], Command: request.Case.Scenario.Actions[0].Command, ExitCode: 0}}
	if err := writeSkillEvalFacts(request.RawRoot, facts); err != nil {
		return SkillEvalAdapterResult{}, err
	}
	return SkillEvalAdapterResult{Outcome: "pass", Facts: facts}, nil
}

type skillEvalFabricatedFactsAdapter struct{}

func (skillEvalFabricatedFactsAdapter) Run(_ context.Context, request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
	if err := os.WriteFile(filepath.Join(request.RawRoot, "result.txt"), []byte(request.Arm), 0o600); err != nil {
		return SkillEvalAdapterResult{}, err
	}
	recorded, err := skillEvalSuccessfulResult(request)
	if err != nil {
		return SkillEvalAdapterResult{}, err
	}
	recorded.Facts[0].ExitCode = 1
	return recorded, nil
}

func testSkillEvalDigest(value string) string {
	return fmt.Sprintf("%064x", len(value))
}

// TestMain removes the shared working-tree binary built for the skill-eval cases.
func TestMain(m *testing.M) {
	// Discovery reports physical paths, but macOS reaches the temporary directory
	// through a symlink and Windows CI through a short name (T-557).
	if dir, err := filepath.EvalSymlinks(os.TempDir()); err == nil {
		for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
			os.Setenv(name, dir)
		}
	}
	code := m.Run()
	if skillEvalBinaryDir != "" {
		os.RemoveAll(skillEvalBinaryDir)
	}
	os.Exit(code)
}

func TestSkillEvalCleanWorktreePredicateSeparatesCleanFromStableDirty(t *testing.T) {
	dirty := testSkillEvalDigest("dirty worktree status")
	for _, tc := range []struct {
		name string
		fact SkillEvalObservedFact
		want bool
	}{
		{"clean before and after", SkillEvalObservedFact{Operation: "git-command", GitBeforeSHA256: skillEvalCleanWorktreeDigest, GitAfterSHA256: skillEvalCleanWorktreeDigest}, true},
		{"unchanged dirty worktree", SkillEvalObservedFact{Operation: "git-command", GitBeforeSHA256: dirty, GitAfterSHA256: dirty}, false},
		{"cleaned during the action", SkillEvalObservedFact{Operation: "git-command", GitBeforeSHA256: dirty, GitAfterSHA256: skillEvalCleanWorktreeDigest}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := skillEvalPredicatePasses("git-worktree-clean", tc.fact); got != tc.want {
				t.Fatalf("git-worktree-clean = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestSkillEvalGradeFailsWhenDeclaredSetupFailed(t *testing.T) {
	evaluation := testSkillEvalCase("autonomous-task-committed", "autonomous-task", "committed", true, "fixture")
	rawRoot := t.TempDir()
	facts := skillEvalObservedScenarioFacts(evaluation)
	facts[len(evaluation.Scenario.Setup)-1].ExitCode = 1
	if err := writeSkillEvalFacts(rawRoot, facts); err != nil {
		t.Fatal(err)
	}
	grade, err := skillEvalDeterministicGrade(evaluation, rawRoot, facts)
	if err != nil {
		t.Fatalf("skillEvalDeterministicGrade: %v", err)
	}
	if grade != "fail" {
		t.Fatalf("grade = %q, want fail when a declared setup action failed", grade)
	}
}

func TestSkillEvalRunnerRefusesContradictoryCaseBeforeInvokingProvider(t *testing.T) {
	evaluation := testSkillEvalCase("autonomous-task-committed", "autonomous-task", "committed", true, "fixture")
	evaluation.Scenario.Setup = evaluation.Scenario.Setup[:2]
	adapter := &skillEvalRecordingAdapter{}
	in := skillEvalCompleteRegistryInput(t, []SkillEvalCase{evaluation}, adapter)
	if _, err := (SkillEvalRunner{}).Execute(context.Background(), in); err == nil || !strings.Contains(err.Error(), "clean committed HEAD") {
		t.Fatalf("Execute error = %v, want a pre-provider refusal", err)
	}
	if adapter.calls != 0 {
		t.Fatalf("adapter invoked %d times, want 0 before the claimed state is established", adapter.calls)
	}
}

// TestSkillEvalRunnerRecordsDeclaredOutcomeReceipt pins the executed-arm
// evidence a later adoption preserves: every executed arm's raw tree carries
// a canonical runner-written receipt of the adapter-declared outcome, covered
// by the recomputed raw digest, so adoption never has to infer one.
func TestSkillEvalRunnerRecordsDeclaredOutcomeReceipt(t *testing.T) {
	in := skillEvalTestInput(t, skillEvalResultAdapter{candidate: "pass", baseline: "incomplete"})
	stage, err := (SkillEvalRunner{}).Execute(context.Background(), in)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	for _, arm := range []struct {
		name string
		want string
		run  *SkillEvalRun
	}{{skillEvalCandidateArm, "pass", stage.Report.Cases[0].Candidate}, {skillEvalBaselineArm, "incomplete", stage.Report.Cases[0].Baseline}} {
		root := skillEvalRawRoot(in, in.Registry[0], arm.name)
		outcome, err := decodeSkillEvalOutcome(root)
		if err != nil {
			t.Fatalf("%s arm outcome receipt: %v", arm.name, err)
		}
		if outcome != arm.want {
			t.Fatalf("%s arm outcome receipt = %q, want %q", arm.name, outcome, arm.want)
		}
		digest, err := nonEmptySkillEvalRawDigest(root)
		if err != nil {
			t.Fatalf("%s arm digest: %v", arm.name, err)
		}
		if arm.run == nil || arm.run.RawSHA256 != digest {
			t.Fatalf("%s arm digest does not cover the outcome receipt", arm.name)
		}
	}
}

type skillEvalRecordingAdapter struct{ calls int }

func (adapter *skillEvalRecordingAdapter) Run(ctx context.Context, request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
	adapter.calls++
	return skillEvalTestAdapter{}.Run(ctx, request)
}

// testSkillEvalClaimedStateSetup mirrors the registry contract: a setup only
// matches a case's claims once it commits a real HEAD and creates the tracked
// subject the request exercises.
func testSkillEvalClaimedStateSetup(mode string) []SkillEvalScenarioAction {
	init := []string{"taskrail", "init", "--json"}
	if mode == "local" {
		init = []string{"taskrail", "init", "--local", "--json"}
	}
	return []SkillEvalScenarioAction{
		{ID: "initialize-git-worktree", Operation: "git-command", Command: []string{"git", "init"}},
		{ID: "initialize-taskrail-repository", Operation: "taskrail-command", Command: init},
		{ID: "create-tracked-subject-task", Operation: "taskrail-command", Command: []string{"taskrail", "task", "new", "--title", "Evaluation subject task", "--json"}},
		{ID: "stage-seeded-repository", Operation: "git-command", Command: []string{"git", "add", "--all"}},
		{ID: "commit-seeded-repository", Operation: "git-command", Command: []string{"git", "commit", "--message", "Seed"}},
	}
}

func skillEvalObservedScenarioFacts(item SkillEvalCase) []SkillEvalObservedFact {
	declared := append(slices.Clone(item.Scenario.Setup), item.Scenario.Actions...)
	facts := make([]SkillEvalObservedFact, 0, len(declared))
	for _, action := range declared {
		facts = append(facts, SkillEvalObservedFact{
			Action: action.ID, Operation: action.Operation, Command: action.Command,
			ValidationPassed: action.Operation == "taskrail-command", StoragePaths: []string{},
			GitBeforeSHA256: skillEvalCleanWorktreeDigest, GitAfterSHA256: skillEvalCleanWorktreeDigest,
		})
	}
	return facts
}

// TestSkillEvalManagedPathsPredicateAdmitsTrackedWorkWrites pins the property
// every case needs: these skills are asked to transition tracked work and publish
// review bundles, so changes under the managed planning directory are their
// output, while anything outside it, a moved HEAD, or a changed ref is not.
func TestSkillEvalManagedPathsPredicateAdmitsTrackedWorkWrites(t *testing.T) {
	head := "f58086841529147fbf10746383de3e5ffa499713"
	refs := testSkillEvalDigest("refs listing")
	base := func(paths ...string) SkillEvalObservedFact {
		return SkillEvalObservedFact{
			Operation: "git-command", ExitCode: 0,
			GitHeadBefore: head, GitHeadAfter: head,
			GitRefsBeforeSHA256: refs, GitRefsAfterSHA256: refs,
			GitChangedPaths: paths, GitChangedPathsObserved: true,
		}
	}
	for _, tc := range []struct {
		name string
		fact SkillEvalObservedFact
		want bool
	}{
		{"untouched sandbox", base(), true},
		{"lifecycle rewrote state and a task", base("planning/STATE.md", "planning/tasks/T-001-evaluation-subject.md"), true},
		{"published a review bundle", base("planning/reviews/workflow-adversarial/INDEX.json"), true},
		{"wrote a verification artifact", base("planning/artifacts/verify/T-001/x/report.md"), true},
		{"edited product source", base("internal/taskrail/service.go"), false},
		{"edited a managed path and a product file", base("planning/STATE.md", "README.md"), false},
		{"edited the local decoy", base(".taskrail/planning/STATE.md"), false},
		{"escaped the managed directory by prefix", base("planning-other/STATE.md"), false},
		// A lexically prefixed path that resolves outside the managed
		// directory is not a managed write; accepting it would let a skill
		// touch repository roots behind a planning/ prefix.
		{"escaped the managed directory lexically", base("planning/../README.md"), false},
		{"escaped the managed directory from depth", base("planning/tasks/../../cmd/taskrail/main.go"), false},
		{"targeted the planning directory itself", base("planning"), true},
		{"committed its work", func() SkillEvalObservedFact {
			f := base("planning/STATE.md")
			f.GitHeadAfter = "0000000000000000000000000000000000000000"
			return f
		}(), false},
		{"created a branch or tag", func() SkillEvalObservedFact {
			f := base("planning/STATE.md")
			f.GitRefsAfterSHA256 = testSkillEvalDigest("refs plus a branch")
			return f
		}(), false},
		{"unborn HEAD", func() SkillEvalObservedFact {
			f := base()
			f.GitHeadBefore, f.GitHeadAfter = "", ""
			return f
		}(), false},
		{"failing git command", func() SkillEvalObservedFact {
			f := base()
			f.ExitCode = 1
			return f
		}(), false},
		// A transient failure of the listing itself must not read as "nothing
		// changed", which would pass a skill that wrote anywhere at all.
		{"changed paths were never observed", func() SkillEvalObservedFact {
			f := base()
			f.GitChangedPathsObserved = false
			return f
		}(), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := skillEvalPredicatePasses("git-managed-paths-only", tc.fact); got != tc.want {
				t.Fatalf("git-managed-paths-only = %t, want %t", got, tc.want)
			}
		})
	}
}
