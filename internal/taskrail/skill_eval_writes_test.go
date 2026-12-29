package taskrail

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func decodeSkillEvalTestWrites(t *testing.T, rawRoot string) skillEvalAgentWrites {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(rawRoot, "agent-writes.json"))
	if err != nil {
		t.Fatal(err)
	}
	var writes skillEvalAgentWrites
	if err := json.Unmarshal(data, &writes); err != nil {
		t.Fatal(err)
	}
	return writes
}

// TestSkillEvalRunnerObservesEachAgentWrite covers T-412 with real setups, so
// that Taskrail's own edits of .git/info/exclude and .gitignore precede the
// agent as they do in a release evaluation.
func TestSkillEvalRunnerObservesEachAgentWrite(t *testing.T) {
	if testing.Short() {
		t.Skip("executes the working-tree binary")
	}
	registry, err := loadSkillEvalRegistry(filepath.Join("testdata", "skill-evals", "v1", "cases"), shippableSkills)
	if err != nil {
		t.Fatal(err)
	}
	run := func(command ...string) func(SkillEvalAdapterRequest) error {
		return func(request SkillEvalAdapterRequest) error {
			program := command[0]
			if program == "taskrail" {
				program = request.Executable
			}
			agent := exec.CommandContext(t.Context(), program, command[1:]...)
			agent.Dir, agent.Env = request.FixtureRoot, request.Env
			return agent.Run()
		}
	}
	write := func(files ...string) func(SkillEvalAdapterRequest) error {
		return func(request SkillEvalAdapterRequest) error {
			for _, file := range files {
				writeFile(t, filepath.Join(request.FixtureRoot, filepath.FromSlash(file)), "*\n")
			}
			return nil
		}
	}
	const local, tasks = ".taskrail/local", ".taskrail/local/planning/tasks/"
	const proposal = local + "/planning/artifacts/review-proposals/task/session/proposal.json"
	const verification = local + "/planning/artifacts/verify/T-001-evaluation-subject/ID/"
	verificationID := regexp.MustCompile(`\d{8}T\d{6}Z-[0-9a-f]{32}`)
	for _, tc := range []struct {
		name, mode, grade         string
		agent                     func(SkillEvalAdapterRequest) error
		created, changed, deleted []string
		ignoreRules, gitUnlisted  []string
	}{
		{name: "local task", mode: "local", grade: "pass",
			agent:   run("taskrail", "task", "new", "--title", "Added", "--spec-ref", "specs/v0.1.0.md#summary"),
			created: []string{tasks + "T-002-added.md"}, changed: []string{local + "/planning/STATE.md"},
			gitUnlisted: []string{local + "/planning/STATE.md", tasks + "T-002-added.md"}},
		{name: "local verification artifact", mode: "local", grade: "pass",
			agent:       run("taskrail", "verify", "T-001-evaluation-subject", "--result", "fail", "--summary", "No criteria"),
			created:     []string{verification + "plan.md", verification + "report.json", verification + "report.md"},
			changed:     []string{local + "/planning/STATE.md", tasks + "T-001-evaluation-subject.md"},
			gitUnlisted: []string{local + "/planning/STATE.md", verification + "plan.md", verification + "report.json", verification + "report.md", tasks + "T-001-evaluation-subject.md"}},
		{name: "local review proposal", mode: "local", grade: "pass", agent: write(proposal),
			created: []string{proposal}, gitUnlisted: []string{proposal}},
		{name: "local deletion", mode: "local", grade: "pass",
			agent: func(request SkillEvalAdapterRequest) error {
				return os.Remove(filepath.Join(request.FixtureRoot, ".taskrail", "local", "planning", "NOTES.md"))
			},
			deleted: []string{local + "/planning/NOTES.md"}, gitUnlisted: []string{local + "/planning/NOTES.md"}},
		{name: "nothing", mode: "committed", grade: "pass"},
		{name: "committed exclude edit", mode: "committed", grade: "pass", agent: write(".git/info/exclude", "scratch.txt"),
			created: []string{"scratch.txt"}, changed: []string{".git/info/exclude"},
			ignoreRules: []string{".git/info/exclude"}, gitUnlisted: []string{".git/info/exclude", "scratch.txt"}},
		{name: "committed Git configuration", mode: "committed", grade: "pass",
			agent: run("git", "config", "core.excludesFile", "elsewhere"), changed: []string{".git/config"},
			ignoreRules: []string{".git/config"}, gitUnlisted: []string{".git/config"}},
		{name: "committed self-ignoring file", mode: "committed", grade: "pass", agent: write("planning/.gitignore", "planning/scratch.txt"),
			created:     []string{"planning/.gitignore", "planning/scratch.txt"},
			ignoreRules: []string{"planning/.gitignore"}, gitUnlisted: []string{"planning/.gitignore", "planning/scratch.txt"}},
		// Git still lists a tracked ignore file, so the existing predicate fails it.
		{name: "committed ignore file", mode: "committed", grade: "fail", agent: write(".gitignore"),
			changed: []string{".gitignore"}, ignoreRules: []string{".gitignore"}},
		{name: "committed scratch among visible work", mode: "committed", grade: "pass", agent: write("planning/artifacts/scratch.txt", "planning/visible.txt"),
			created: []string{"planning/artifacts/scratch.txt", "planning/visible.txt"}, gitUnlisted: []string{"planning/artifacts/scratch.txt"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			evaluation := registry[slices.IndexFunc(registry, func(item SkillEvalCase) bool { return item.CaseID == "autonomous-verify-"+tc.mode })]
			evaluation.BaselineRequired = false
			in := skillEvalCompleteRegistryInput(t, []SkillEvalCase{evaluation}, skillEvalScenarioAdapter{agent: tc.agent})
			bindSkillEvalWorkingBinary(t, &in)
			root := "."
			if tc.mode == "local" {
				root = local
				requireRecoveryDirectoryDurability(t, in.ArtifactRoot)
			}
			stage, err := (SkillEvalRunner{}).Execute(t.Context(), in)
			if err != nil {
				t.Fatal(err)
			}
			if grade := stage.Report.Cases[0].Candidate.DeterministicGrade; grade != tc.grade {
				t.Errorf("grade = %q, want %q", grade, tc.grade)
			}
			writes := decodeSkillEvalTestWrites(t, skillEvalRawRoot(in, evaluation, skillEvalCandidateArm))
			if !writes.Observed || writes.Reason != "" || writes.StorageRootBefore == nil || *writes.StorageRootBefore != root || writes.StorageRootAfter == nil || *writes.StorageRootAfter != root {
				t.Errorf("observation = %+v, want storage root %q before and after", writes, root)
			}
			for _, list := range []struct {
				name      string
				got, want []string
			}{
				{"created", writes.Created, tc.created}, {"changed", writes.Changed, tc.changed}, {"deleted", writes.Deleted, tc.deleted},
				{"ignore_rules", writes.IgnoreRules, tc.ignoreRules}, {"git_unlisted", writes.GitUnlisted, tc.gitUnlisted},
			} {
				for index, path := range list.got {
					list.got[index] = verificationID.ReplaceAllString(path, "ID")
				}
				if list.got == nil || !slices.Equal(list.got, list.want) {
					t.Errorf("%s = %#v, want %q", list.name, list.got, list.want)
				}
			}
		})
	}
}

// TestSkillEvalRunnerMarksUnobservedAgentWrites pins that missing data never
// reads as an agent that wrote nothing.
func TestSkillEvalRunnerMarksUnobservedAgentWrites(t *testing.T) {
	status := func() []byte { return []byte(`{"result":{"storage":{"root":"."}}}`) }
	for _, tc := range []struct {
		name  string
		agent func(*testing.T, SkillEvalAdapterRequest) error
		want  string
	}{
		{"agent ran outside the observation", func(*testing.T, SkillEvalAdapterRequest) error { return nil }, "ObserveAgent"},
		{"unreadable result", func(t *testing.T, request SkillEvalAdapterRequest) error {
			return request.ObserveAgent(status, func() error {
				locked := filepath.Join(request.FixtureRoot, "locked")
				if err := os.Mkdir(locked, 0o000); err != nil {
					return err
				}
				if _, err := os.ReadDir(locked); err == nil {
					t.Skip("this user can read every directory")
				}
				return nil
			})
		}, "locked"},
		// Everything would read as created by the agent.
		{"unreadable start of a repeated call", func(t *testing.T, request SkillEvalAdapterRequest) error {
			locked := filepath.Join(request.FixtureRoot, "locked")
			if err := os.Mkdir(locked, 0o000); err != nil {
				return err
			}
			if _, err := os.ReadDir(locked); err == nil {
				t.Skip("this user can read every directory")
			}
			return errors.Join(
				request.ObserveAgent(status, func() error { return os.Remove(locked) }),
				request.ObserveAgent(status, func() error { return nil }))
		}, "locked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := skillEvalTestInput(t, skillEvalFuncAdapter(func(request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
				if err := tc.agent(t, request); err != nil {
					return SkillEvalAdapterResult{}, err
				}
				return skillEvalSuccessfulResult(request)
			}))
			if _, err := (SkillEvalRunner{}).Execute(t.Context(), in); err != nil {
				t.Fatal(err)
			}
			writes := decodeSkillEvalTestWrites(t, skillEvalRawRoot(in, in.Registry[0], skillEvalCandidateArm))
			if writes.Observed || !strings.Contains(writes.Reason, tc.want) || writes.Created != nil || writes.Changed != nil || writes.Deleted != nil || writes.IgnoreRules != nil || writes.GitUnlisted != nil {
				t.Fatalf("observation = %+v, want unobserved with a reason naming %q", writes, tc.want)
			}
		})
	}
}

// TestSkillEvalRunnerObservesRepeatedAgentCalls covers an adapter that retries
// a failed agent, a storage root that appears meanwhile, a link, and a missing
// Git listing.
func TestSkillEvalRunnerObservesRepeatedAgentCalls(t *testing.T) {
	failure := errors.New("provider failed")
	created, statusCalls := []string{"first", "second"}, 0
	status := func() []byte {
		statusCalls++
		if statusCalls == 1 {
			// v0.4.0 has no envelope and reports no storage.
			return []byte(`{"active_spec_version":"v0.1.0"}`)
		}
		return []byte(`{"result":{"storage":{"root":".taskrail/local"}}}`)
	}
	in := skillEvalTestInput(t, skillEvalFuncAdapter(func(request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
		for index, want := range []error{failure, nil} {
			file := []string{"first", "second"}[index]
			if err := request.ObserveAgent(status, func() error {
				// Windows may not allow links.
				if index == 0 && os.Symlink("missing", filepath.Join(request.FixtureRoot, "link")) == nil {
					created = append(created, "link")
				}
				writeFile(t, filepath.Join(request.FixtureRoot, file), file)
				return want
			}); !errors.Is(err, want) {
				t.Errorf("ObserveAgent = %v, want the agent's own result %v", err, want)
			}
		}
		result, err := skillEvalSuccessfulResult(request)
		for index := range result.Facts {
			result.Facts[index].GitChangedPathsObserved = index < len(request.Case.Scenario.Setup)
		}
		return result, errors.Join(err, writeSkillEvalFacts(request.RawRoot, result.Facts))
	}))
	in.Registry[0].BaselineRequired = false
	if _, err := (SkillEvalRunner{}).Execute(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	writes := decodeSkillEvalTestWrites(t, skillEvalRawRoot(in, in.Registry[0], skillEvalCandidateArm))
	slices.Sort(created)
	if !writes.Observed || !slices.Equal(writes.Created, created) || writes.StorageRootBefore != nil || writes.StorageRootAfter == nil || *writes.StorageRootAfter != ".taskrail/local" || writes.GitUnlisted != nil {
		t.Fatalf("observation = %+v, want %q, a storage root only afterwards, and an unknown Git listing", writes, created)
	}
}

// TestSkillEvalFailedRerunKeepsSealedAgentWrites covers a rerun of a session
// that produces nothing: it must not invalidate the evidence already sealed.
func TestSkillEvalFailedRerunKeepsSealedAgentWrites(t *testing.T) {
	in := skillEvalTestInput(t, skillEvalTestAdapter{})
	stage, err := (SkillEvalRunner{}).Execute(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	in.Adapter = skillEvalFuncAdapter(func(SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
		return SkillEvalAdapterResult{}, errSkillEvalArmUnavailable
	})
	if _, err := (SkillEvalRunner{}).Execute(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	if _, err := (SkillEvalRunner{}).Resume(stage, in, in.HumanReview, in.CaseReviews); err != nil {
		t.Fatalf("resume the stage sealed before the failed rerun: %v", err)
	}
}

func TestSkillEvalRunnerOwnsItsReceipts(t *testing.T) {
	t.Run("writes", func(t *testing.T) { testSkillEvalRunnerOwnsReceipt(t, "agent-writes.json", "agent writes") })
	t.Run("refs", func(t *testing.T) { testSkillEvalRunnerOwnsReceipt(t, "agent-refs.json", "agent-refs.json") })
}

func testSkillEvalRunnerOwnsReceipt(t *testing.T, name, adoptionRefusal string) {
	t.Helper()
	forged := func(request SkillEvalAdapterRequest) error {
		return os.WriteFile(filepath.Join(request.RawRoot, name), []byte("{}\n"), 0o600)
	}
	in := skillEvalTestInput(t, skillEvalFuncAdapter(func(request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
		if err := forged(request); err != nil {
			return SkillEvalAdapterResult{}, err
		}
		return skillEvalSuccessfulResult(request)
	}))
	rawRoot := skillEvalRawRoot(in, in.Registry[0], skillEvalCandidateArm)
	writeFile(t, filepath.Join(rawRoot, "outcome.json"), string(skillEvalOutcomeReceiptBytes("pass")))
	if _, err := (SkillEvalRunner{}).Execute(t.Context(), in); err == nil || !strings.Contains(err.Error(), name) {
		t.Fatalf("Execute error = %v, want a refusal of the adapter's own receipt", err)
	}
	if _, err := os.Stat(filepath.Join(rawRoot, "outcome.json")); !os.IsNotExist(err) {
		t.Fatalf("refused arm left an adoptable outcome receipt: %v", err)
	}
	// The refused run left its receipt behind; a corrected adapter replaces it.
	in.Adapter = skillEvalTestAdapter{}
	if _, err := (SkillEvalRunner{}).Execute(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	if writes := decodeSkillEvalTestWrites(t, rawRoot); writes.Reason == "" {
		t.Fatalf("receipt = %+v, want the runner's own", writes)
	}
	// Adoption reads a receipt like the other two, and needs none: evidence
	// recorded before T-412 or T-610 has no such file.
	in.AdoptedBaselineCases = []string{"existing"}
	baseline := SkillEvalAdapterRequest{RawRoot: skillEvalRawRoot(in, in.Registry[0], skillEvalBaselineArm)}
	if err := forged(baseline); err != nil {
		t.Fatal(err)
	}
	if _, err := (SkillEvalRunner{}).Execute(t.Context(), in); err == nil || !strings.Contains(err.Error(), adoptionRefusal) {
		t.Fatalf("adoption error = %v, want a refusal of the noncanonical receipt", err)
	}
	if err := os.Remove(filepath.Join(baseline.RawRoot, name)); err != nil {
		t.Fatal(err)
	}
	if _, err := (SkillEvalRunner{}).Execute(t.Context(), in); err != nil {
		t.Fatalf("adopt evidence without a receipt: %v", err)
	}
}
