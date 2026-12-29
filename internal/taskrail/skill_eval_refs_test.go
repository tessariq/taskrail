package taskrail

import (
	"cmp"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestSkillEvalRepositoryRefsSeesEveryMove covers T-610 with real Git in both ref
// formats. Packing rewrites the ref files without moving a ref, and Git does it
// by itself, so it must not read as a change.
func TestSkillEvalRepositoryRefsSeesEveryMove(t *testing.T) {
	// A developer's own Git settings, such as signed tags, must not matter.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("GIT_DEFAULT_REF_FORMAT", "files")
	// A hook exports GIT_DIR, and Git would then commit to the real repository.
	redirecting, err := gitRepositoryVariables()
	if err != nil {
		t.Fatal(err)
	}
	redirecting = append(redirecting, "GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS")
	environment := slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(redirecting, name)
	})
	for _, format := range []string{"files", "reftable"} {
		repository := t.TempDir()
		run := func(t *testing.T, args ...string) {
			t.Helper()
			command := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=Agent", "-c", "user.email=agent@example.invalid"}, args...)...)
			command.Dir, command.Env = repository, environment
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, output)
			}
		}
		initialize := []string{"init", "--quiet", "--initial-branch=main"}
		if format == "reftable" {
			initialize = append(initialize, "--ref-format=reftable")
		}
		command := exec.CommandContext(t.Context(), "git", append(initialize, repository)...)
		command.Env = environment
		if output, err := command.CombinedOutput(); err != nil {
			if format == "reftable" {
				t.Logf("this Git has no reftable format: %s", output)
				continue
			}
			t.Fatalf("git init: %v\n%s", err, output)
		}
		run(t, "commit", "--quiet", "--allow-empty", "--message", "seed")
		run(t, "tag", "seeded")
		for _, tc := range []struct {
			name string
			args []string
			want []string
		}{
			{"pack", []string{"pack-refs", "--all"}, nil},
			{"commit", []string{"commit", "--quiet", "--allow-empty", "--message", "agent"}, []string{"refs/heads/main"}},
			{"amend", []string{"commit", "--quiet", "--allow-empty", "--amend", "--message", "amended"}, []string{"refs/heads/main"}},
			{"pack over a stale entry", []string{"pack-refs", "--all"}, nil},
			{"tag", []string{"tag", "added"}, []string{"refs/tags/added"}},
			{"new branch", []string{"switch", "--quiet", "--create", "other"}, []string{"HEAD", "refs/heads/other"}},
			{"existing branch at the same commit", []string{"switch", "--quiet", "main"}, []string{"HEAD"}},
			{"detach", []string{"switch", "--quiet", "--detach"}, []string{"HEAD"}},
			{"delete a packed tag", []string{"tag", "--delete", "seeded"}, []string{"refs/tags/seeded"}},
		} {
			t.Run(format+" "+tc.name, func(t *testing.T) {
				before, err := skillEvalRepositoryRefs(repository)
				if err != nil {
					t.Fatal(err)
				}
				run(t, tc.args...)
				after, err := skillEvalRepositoryRefs(repository)
				if err != nil {
					t.Fatal(err)
				}
				want := tc.want
				if format == "reftable" && want != nil {
					want = []string{"reftable"}
				}
				if got := skillEvalChangedRefs(before, after); !slices.Equal(got, want) {
					t.Fatalf("changed refs = %q, want %q", got, want)
				}
			})
		}
	}
}

// TestSkillEvalGradeRequiresUnmovedRefs follows one observation through both
// arms, adoption, and evidence that predates it.
func TestSkillEvalGradeRequiresUnmovedRefs(t *testing.T) {
	writeRefs := func(t *testing.T, request SkillEvalAdapterRequest, refs map[string]string) {
		for name, content := range refs {
			writeFile(t, filepath.Join(request.FixtureRoot, ".git", filepath.FromSlash(name)), content+"\n")
		}
	}
	commit := func(t *testing.T, request SkillEvalAdapterRequest) error {
		writeRefs(t, request, map[string]string{"refs/heads/main": strings.Repeat("b", 40)})
		return nil
	}
	seed := map[string]string{"HEAD": "ref: refs/heads/main", "refs/heads/main": strings.Repeat("a", 40)}
	for _, tc := range []struct {
		name, grade, reason string
		predicate           string
		changed             []string
		agent               func(*testing.T, SkillEvalAdapterRequest) error
	}{
		{name: "unmoved", grade: "pass", changed: []string{}, agent: func(*testing.T, SkillEvalAdapterRequest) error { return nil }},
		{name: "commit", grade: "fail", changed: []string{"refs/heads/main"}, agent: commit},
		{name: "commit by a publishing skill", grade: "fail", predicate: "git-publication-only", changed: []string{"refs/heads/main"}, agent: commit},
		// Git writes this HEAD when it keeps the refs somewhere else.
		{name: "unknown ref storage", grade: "fail", reason: "storage", agent: func(t *testing.T, request SkillEvalAdapterRequest) error {
			writeRefs(t, request, map[string]string{"HEAD": "ref: refs/heads/.invalid"})
			return nil
		}},
		{name: "unreadable HEAD", grade: "fail", reason: "HEAD", agent: func(_ *testing.T, request SkillEvalAdapterRequest) error {
			return os.Remove(filepath.Join(request.FixtureRoot, ".git", "HEAD"))
		}},
		{name: "agent outside the observation", grade: "fail", reason: "ObserveAgent"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := skillEvalTestInput(t, skillEvalFuncAdapter(func(request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
				writeRefs(t, request, seed)
				if tc.agent != nil {
					// A further turn must not become the new starting point.
					for _, turn := range []func() error{func() error { return tc.agent(t, request) }, func() error { return nil }} {
						if err := request.ObserveAgent(func() []byte { return nil }, turn); err != nil {
							return SkillEvalAdapterResult{}, err
						}
					}
				}
				return skillEvalManagedPathsResult(request)
			}))
			evaluation := &in.Registry[0]
			evaluation.Scenario.Actions[0] = SkillEvalScenarioAction{ID: "run-assertion", Operation: "git-command", Command: []string{"git", "status"}}
			evaluation.Oracle.Assertions[0].Predicate = cmp.Or(tc.predicate, "git-managed-paths-only")
			execute := func() SkillEvalCaseReport {
				t.Helper()
				stage, err := (SkillEvalRunner{}).Execute(t.Context(), in)
				if err != nil {
					t.Fatal(err)
				}
				return stage.Report.Cases[0]
			}
			item := execute()
			if item.Candidate.DeterministicGrade != tc.grade || item.Baseline.DeterministicGrade != tc.grade {
				t.Errorf("grades = %q and %q, want %q", item.Candidate.DeterministicGrade, item.Baseline.DeterministicGrade, tc.grade)
			}
			rawRoot := skillEvalRawRoot(in, *evaluation, skillEvalBaselineArm)
			refs, err := readSkillEvalAgentRefs(rawRoot)
			if err != nil {
				t.Fatal(err)
			}
			if refs == nil || refs.Observed != (tc.changed != nil) || !strings.Contains(refs.Reason, tc.reason) || !slices.Equal(refs.Changed, tc.changed) {
				t.Errorf("receipt = %+v, want changed %q and a reason naming %q", refs, tc.changed, tc.reason)
			}
			in.AdoptedBaselineCases = []string{evaluation.CaseID}
			if got := execute().Baseline.DeterministicGrade; got != tc.grade {
				t.Errorf("adopted grade = %q, want the executed %q", got, tc.grade)
			}
			// A sealed baseline from before T-610 must keep its recorded grade.
			if err := os.Remove(filepath.Join(rawRoot, skillEvalAgentRefsFile)); err != nil {
				t.Fatal(err)
			}
			if got := execute().Baseline.DeterministicGrade; got != "pass" {
				t.Errorf("grade adopted without the receipt = %q, want pass", got)
			}
		})
	}
}

// TestSkillEvalAgentRefsReceiptKeepsAnyReason covers a ref whose name is not
// valid UTF-8. The runner must fail that arm, not refuse its own receipt, which
// would discard every finished arm.
func TestSkillEvalAgentRefsReceiptKeepsAnyReason(t *testing.T) {
	rawRoot := t.TempDir()
	observer := &skillEvalAgentObserver{refsErr: errors.New("open .git/refs/heads/caf\xe9: invalid argument")}
	if err := writeSkillEvalReceipt(rawRoot, skillEvalAgentRefsFile, nil, observer.refs()); err != nil {
		t.Fatal(err)
	}
	refs, err := readSkillEvalAgentRefs(rawRoot)
	if err != nil || refs == nil || refs.unmoved() {
		t.Fatalf("receipt = %+v, %v; want a readable one that is not unmoved", refs, err)
	}
}

// skillEvalManagedPathsResult reports facts that satisfy git-managed-paths-only
// and git-publication-only on their own: they surround the final action only, as
// every adapter's do.
func skillEvalManagedPathsResult(request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
	result, err := skillEvalSuccessfulResult(request)
	if err != nil {
		return SkillEvalAdapterResult{}, err
	}
	for index := range result.Facts {
		result.Facts[index].GitHeadBefore, result.Facts[index].GitHeadAfter = "head", "head"
		result.Facts[index].GitTrackedBeforeSHA256, result.Facts[index].GitTrackedAfterSHA256 = skillEvalCleanWorktreeDigest, skillEvalCleanWorktreeDigest
	}
	return result, writeSkillEvalFacts(request.RawRoot, result.Facts)
}
