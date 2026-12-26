package taskrail

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type skillEvalFuncAdapter func(SkillEvalAdapterRequest) (SkillEvalAdapterResult, error)

func (adapter skillEvalFuncAdapter) Run(_ context.Context, request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
	return adapter(request)
}

// TestSkillEvalArmSeesOnlyItsScenario covers T-411: agents read the seed as
// scenario input, and a baseline's bare taskrail was the candidate build.
func TestSkillEvalArmSeesOnlyItsScenario(t *testing.T) {
	registryRoot := filepath.Join(t.TempDir(), "registry")
	writeSkillEvalFixture(t, registryRoot, "autonomous-task", "committed", "task-committed", true, true)
	writeSkillEvalFixture(t, registryRoot, "autonomous-task", "local", "task-local", true, true)
	registry, err := loadSkillEvalRegistry(registryRoot, []string{"autonomous-task"})
	if err != nil {
		t.Fatal(err)
	}
	type view struct{ files, taskrails, leaks []string }
	views := map[string]view{}
	var previous SkillEvalAdapterRequest
	var in SkillEvalRunInput
	in = skillEvalCompleteRegistryInput(t, registry, skillEvalFuncAdapter(func(request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
		if previous.Executable != "" {
			if _, err := os.Stat(previous.Executable); !os.IsNotExist(err) {
				t.Errorf("%s arm can still open the previous arm's binary: %v", request.Arm, err)
			}
		}
		previous = request
		// Local mode refuses a symlinked path component, and macOS links /tmp.
		if resolved, err := filepath.EvalSymlinks(request.FixtureRoot); err != nil || resolved != request.FixtureRoot {
			t.Errorf("%s arm runs in %s, which resolves to %s, %v", request.Arm, request.FixtureRoot, resolved, err)
		}
		// Neither a rewritten command nor an edited source may reach a later arm.
		command := request.Case.Scenario.Setup[0].Command
		if command[0] != "git" {
			t.Errorf("%s arm got command %q from an earlier arm", request.Arm, command)
		}
		command[0] = request.Executable
		writeFile(t, filepath.Join(in.CandidateSkillsRoot, "autonomous-task", "SKILL.md"), "edited during the run\n")
		var seen view
		if err := fs.WalkDir(os.DirFS(request.FixtureRoot), ".", func(path string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				seen.files = append(seen.files, path)
			}
			return err
		}); err != nil {
			return SkillEvalAdapterResult{}, err
		}
		for _, variable := range request.Env {
			name, value, _ := strings.Cut(variable, "=")
			if strings.HasPrefix(name, "TASKRAIL") || name == "GIT_DIR" || strings.Contains(value, in.CandidateExecutablePath) || strings.Contains(value, in.BaselineExecutablePath) {
				seen.leaks = append(seen.leaks, name)
			}
			if name != "PATH" {
				continue
			}
			for _, directory := range filepath.SplitList(value) {
				for _, name := range []string{"taskrail", "taskrail.exe", "candidate-taskrail", "baseline-taskrail"} {
					if contents, err := os.ReadFile(filepath.Join(directory, name)); err == nil {
						seen.taskrails = append(seen.taskrails, string(contents))
					}
				}
			}
		}
		skill, err := os.ReadFile(filepath.Join(request.SkillsRoot, "autonomous-task", "SKILL.md"))
		if err != nil || string(skill) != request.Arm+" autonomous-task\n" {
			t.Errorf("%s arm got skill %q, %v", request.Arm, skill, err)
		}
		if request.Case.fixtureRoot != "" {
			t.Errorf("%s arm can reach the registry at %s", request.Arm, request.Case.fixtureRoot)
		}
		views[request.Case.CaseID+"/"+request.Arm] = seen
		return skillEvalSuccessfulResult(request)
	}))
	installed := t.TempDir()
	for _, name := range []string{"taskrail", "taskrail.exe"} {
		if err := os.WriteFile(filepath.Join(installed, name), []byte("installed binary"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	linked := filepath.Join(t.TempDir(), "tmp")
	if err := os.Symlink(t.TempDir(), linked); err == nil {
		t.Setenv("TMPDIR", linked)
	}
	t.Setenv("PATH", strings.Join([]string{installed, filepath.Dir(in.CandidateExecutablePath), filepath.Dir(in.BaselineExecutablePath), os.Getenv("PATH")}, string(os.PathListSeparator)))
	t.Setenv("TASKRAIL", filepath.Join(installed, "taskrail"))
	t.Setenv("GIT_DIR", filepath.Join(installed, ".git"))
	t.Setenv("EVAL_BASELINE_BINARY", in.BaselineExecutablePath)
	if _, err := (SkillEvalRunner{}).Execute(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	if len(views) != 3 {
		t.Fatalf("observed arms = %v, want both committed arms and the local candidate", views)
	}
	for arm, seen := range views {
		var files []string
		if strings.HasPrefix(arm, "task-local/") {
			files = []string{skillEvalLocalDecoyPath, "git-provenance.txt"}
		}
		if !slices.Equal(seen.files, files) {
			t.Errorf("%s sees %v, want %v", arm, seen.files, files)
		}
		if want := []string{filepath.Base(filepath.FromSlash(arm)) + " binary"}; !slices.Equal(seen.taskrails, want) {
			t.Errorf("%s resolves taskrail to %q, want %q", arm, seen.taskrails, want)
		}
		if len(seen.leaks) != 0 {
			t.Errorf("%s environment keeps %v", arm, seen.leaks)
		}
	}
}

func TestSkillEvalArmEnvironmentKeepsOnlySafeEntries(t *testing.T) {
	root := t.TempDir()
	tools, shared, bin := filepath.Join(root, "tools"), filepath.Join(root, "shared"), filepath.Join(root, "bin")
	for _, file := range []string{"tools/git", "tools/git.exe", "shared/git", "shared/git.exe", "shared/taskrail", "shared/taskrail.exe"} {
		path := filepath.Join(root, filepath.FromSlash(file))
		writeFile(t, path, "stub")
		if err := os.Chmod(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	list := func(directories ...string) string {
		return "PATH=" + strings.Join(directories, string(os.PathListSeparator))
	}
	// An adopted baseline has no source path.
	sources := []string{filepath.Join(root, "candidate"), ""}
	env, err := skillEvalArmEnvironment([]string{"HOME=kept", "GIT_WORK_TREE=x", "GIT_CONFIG=x", "PWD=x", "TASKRAIL_OTHER=x", list("relative", shared, tools)}, bin, sources)
	if want := []string{"HOME=kept", list(bin, tools)}; err != nil || !slices.Equal(env, want) {
		t.Fatalf("environment = %q, %v, want %q", env, err, want)
	}
	if _, err := skillEvalArmEnvironment([]string{list(shared)}, bin, nil); err == nil || !strings.Contains(err.Error(), "git") || !strings.Contains(err.Error(), shared) {
		t.Fatalf("error = %v, want a refusal naming git and the omitted directory", err)
	}
}

func TestSkillEvalRunnerRefusesHarnessFilesInSetup(t *testing.T) {
	const initialize, install = "initialize-taskrail-repository", "install-skills"
	const skillCopy = ".agents/skills/autonomous-task/SKILL.md"
	for _, tc := range []struct {
		name, action string
		paths        []string
		want         string
	}{
		{"seed", initialize, []string{"planning/STATE.md", "seed.json"}, `"seed.json"`},
		{"skill copy", initialize, []string{skillCopy}, skillCopy},
		{"skill copy for another agent", initialize, []string{".claude/skills/taskrail-repair/SKILL.md"}, "taskrail-repair"},
		{"collapsed directory", initialize, []string{".agents/"}, `".agents/"`},
		{"skills installed by the scenario", install, []string{skillCopy}, ""},
		{"nothing listed", "", nil, "no setup fact lists the seeded paths"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := skillEvalTestInput(t, skillEvalFuncAdapter(func(request SkillEvalAdapterRequest) (SkillEvalAdapterResult, error) {
				result, err := skillEvalSuccessfulResult(request)
				if err != nil {
					return result, err
				}
				for index := range result.Facts {
					result.Facts[index].GitChangedPaths = nil
					if result.Facts[index].Action == tc.action {
						result.Facts[index].GitChangedPaths = tc.paths
					}
				}
				return result, writeSkillEvalFacts(request.RawRoot, result.Facts)
			}))
			setup := in.Registry[0].Scenario.Setup
			in.Registry[0].Scenario.Setup = slices.Insert(setup, 2, SkillEvalScenarioAction{ID: install, Operation: "taskrail-command", Command: []string{"taskrail", "init", "--with-skills", "--json"}})
			// Left by an earlier run of the same session.
			rawRoot := skillEvalRawRoot(in, in.Registry[0], skillEvalCandidateArm)
			writeFile(t, filepath.Join(rawRoot, "outcome.json"), string(skillEvalOutcomeReceiptBytes("pass")))
			_, err := (SkillEvalRunner{}).Execute(t.Context(), in)
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "candidate arm") || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Execute error = %v, want a refusal naming %q", err, tc.want)
			}
			if _, err := os.Stat(filepath.Join(rawRoot, "outcome.json")); !os.IsNotExist(err) {
				t.Fatalf("refused arm left an adoptable outcome receipt: %v", err)
			}
		})
	}
}

func TestSkillEvalRunnerRefusesUnboundArmSourcesBeforeInvokingProvider(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*SkillEvalRunInput)
		want   string
	}{
		{"swapped executables", func(in *SkillEvalRunInput) {
			in.CandidateExecutablePath, in.BaselineExecutablePath = in.BaselineExecutablePath, in.CandidateExecutablePath
		}, "candidate executable"},
		{"baseline skill package", func(in *SkillEvalRunInput) { in.BaselineSkillsRoot = in.CandidateSkillsRoot }, "baseline skills"},
		{"per-skill digest", func(in *SkillEvalRunInput) {
			in.CandidateSkillSHA256["autonomous-task"] = in.BaselineSkillSHA256["autonomous-task"]
		}, `candidate skill "autonomous-task"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			adapter := &skillEvalRecordingAdapter{}
			in := skillEvalTestInput(t, adapter)
			tc.mutate(&in)
			if _, err := (SkillEvalRunner{}).Execute(t.Context(), in); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Execute error = %v, want a refusal naming the %s", err, tc.want)
			}
			if adapter.calls != 0 {
				t.Fatalf("adapter invoked %d times, want 0", adapter.calls)
			}
		})
	}
}
