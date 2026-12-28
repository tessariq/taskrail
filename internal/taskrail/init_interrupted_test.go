package taskrail

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// seedInterruptedInit leaves what a killed first init leaves: its files without the
// marker, which it publishes last, and without the files named in missing.
func seedInterruptedInit(t *testing.T, missing ...string) string {
	t.Helper()
	repo := initGitRepo(t)
	if _, err := interruptedService(t, repo).Init(InitInput{}); err != nil {
		t.Fatal(err)
	}
	for _, name := range append(missing, ".taskrail") {
		if err := os.RemoveAll(filepath.Join(repo, filepath.FromSlash(name))); err != nil {
			t.Fatal(err)
		}
	}
	return repo
}

func interruptedService(t *testing.T, repo string) *Service {
	t.Helper()
	return newTestService(t, repo, time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC))
}

func requireValidLayout(t *testing.T, repo string, version int) {
	t.Helper()
	marker, _, err := readMarker(repo)
	if err != nil || marker.LayoutVersion != version {
		t.Fatalf("layout_version = %d, %v; want %d", marker.LayoutVersion, err, version)
	}
	validation, err := interruptedService(t, repo).Validate()
	if err != nil || !validation.Valid {
		t.Fatalf("validate = %v, %v", validation.Violations, err)
	}
}

func requirePreserved(t *testing.T, repo string, before map[string]string) {
	t.Helper()
	after := snapshotTree(t, repo)
	for name, content := range before {
		if after[name] != content {
			t.Errorf("%s changed", name)
		}
	}
}

// T-594: init took these for an old layout and wrote only a layout 1 marker.
func TestInitWithoutMarker(t *testing.T) {
	t.Parallel()

	const task = "planning/tasks/T-001-example.md"
	tests := map[string]struct {
		seed    func(t *testing.T) string
		outcome InitOutcome
		version int
		refusal []string
	}{
		"empty directories": {
			seed: func(t *testing.T) string {
				return seedInterruptedInit(t, "planning/NOTES.md", "planning/STATE.md", "specs/README.md", "specs/v0.1.0.md", ".gitignore")
			},
			outcome: InitCreated, version: 2,
		},
		"a file that is only named like a directory": {
			seed: func(t *testing.T) string {
				repo := initGitRepo(t)
				writeFile(t, filepath.Join(repo, "notes"), "mine\n")
				return repo
			},
			outcome: InitCreated, version: 2,
		},
		"killed while it wrote the specs": {
			seed: func(t *testing.T) string {
				repo := seedInterruptedInit(t, "specs/README.md", "specs/v0.1.0.md", ".gitignore")
				writeFile(t, filepath.Join(repo, "specs", ".README.md.repotx-1"), "# Sp")
				state := filepath.Join(repo, "planning", "STATE.md")
				data, err := os.ReadFile(state)
				if err != nil {
					t.Fatal(err)
				}
				writeFile(t, state, strings.ReplaceAll(string(data), "\n", "\r\n")) // as Git can check it out
				return repo
			},
			outcome: InitCreated, version: 2,
		},
		"a spec of the user beside the leftovers": {
			seed: func(t *testing.T) string {
				repo := seedInterruptedInit(t, "specs/README.md", "specs/v0.1.0.md")
				writeFile(t, filepath.Join(repo, "specs", "overview.md"), "# Mine\n")
				return repo
			},
			outcome: InitRetrofitPreview,
		},
		"notes of the user beside an empty directory": {
			seed: func(t *testing.T) string {
				repo := seedInterruptedInit(t, "planning/NOTES.md", "planning/STATE.md", "specs")
				writeFile(t, filepath.Join(repo, "notes", "ideas.md"), "mine\n")
				return repo
			},
			outcome: InitRetrofitPreview,
		},
		// init creates planning first, so its plan can be in another directory.
		"starter specs without a planning directory": {
			seed:    func(t *testing.T) string { return seedInterruptedInit(t, "planning") },
			outcome: InitRetrofitPreview,
		},
		"plan in directories that only the lost marker names": {
			seed: func(t *testing.T) string {
				repo := seedLegacyFixtureRepo(t)
				state := filepath.Join(repo, "planning", "STATE.md")
				data, err := os.ReadFile(state)
				if err != nil {
					t.Fatal(err)
				}
				writeFile(t, state, strings.ReplaceAll(string(data), "specs/v0.1.0.md", "docs/specs/v0.1.0.md"))
				return repo
			},
			refusal: []string{"docs/specs/v0.1.0.md", "restore .taskrail/config.yml"},
		},
		"layout 2 plan that lost its marker": {
			seed: func(t *testing.T) string {
				repo := seedFixtureRepo(t)
				writeTask(t, repo, "T-001-example", "Example", "todo", "high", "specs/v0.1.0.md#summary", nil)
				if err := os.RemoveAll(filepath.Join(repo, ".taskrail")); err != nil {
					t.Fatal(err)
				}
				return repo
			},
			outcome: InitAdopted, version: 2,
		},
		"old layout without a required file": {
			seed: func(t *testing.T) string {
				repo := seedLegacyFixtureRepo(t)
				if err := os.Remove(filepath.Join(repo, "specs", "README.md")); err != nil {
					t.Fatal(err)
				}
				return repo
			},
			refusal: []string{"specs/README.md"},
		},
		"old layout without its active spec": {
			seed: func(t *testing.T) string {
				repo := seedLegacyFixtureRepo(t)
				if err := os.Remove(filepath.Join(repo, "specs", "v0.1.0.md")); err != nil {
					t.Fatal(err)
				}
				return repo
			},
			refusal: []string{"specs/v0.1.0.md"},
		},
		"tasks without a state file": {
			seed: func(t *testing.T) string {
				repo := initGitRepo(t)
				writeFile(t, filepath.Join(repo, filepath.FromSlash(task)), "mine\n")
				return repo
			},
			refusal: []string{"planning/STATE.md", "taskrail retrofit"},
		},
		"a STATE.md of something else": {
			seed: func(t *testing.T) string {
				repo := initGitRepo(t)
				writeFile(t, filepath.Join(repo, "planning", "STATE.md"), "# Bavaria\n")
				return repo
			},
			refusal: []string{"planning/STATE.md"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := tt.seed(t)
			before := snapshotTree(t, repo)
			result, err := interruptedService(t, repo).Init(InitInput{})
			requirePreserved(t, repo, before)
			if tt.refusal != nil {
				if err == nil {
					t.Fatalf("init reported %s", result.Outcome)
				}
				for _, want := range tt.refusal {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("error %q does not name %s", err, want)
					}
				}
				if after := snapshotTree(t, repo); !maps.Equal(after, before) {
					t.Errorf("the refusal wrote %v", addedPaths(before, after))
				}
				return
			}
			if err != nil || result.Outcome != tt.outcome {
				t.Fatalf("init = %s, %v; want %s", result.Outcome, err, tt.outcome)
			}
			if result.Outcome == InitRetrofitPreview {
				if _, err := interruptedService(t, repo).Init(InitInput{Apply: true}); err != nil {
					t.Fatal(err)
				}
				requirePreserved(t, repo, before)
				tt.version = 2
			}
			requireValidLayout(t, repo, tt.version)
		})
	}
}

// Earlier builds left these projects. The upgrade that every command advises finishes them.
func TestUpgradeFinishesAProjectWithOnlyItsMarker(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		specs, planning string
		seed            func(t *testing.T) string
	}{
		"nothing but the marker": {"specs", "planning", initGitRepo},
		"custom directories":     {"docs/specs", "work", initGitRepo},
		"state that names the default specs directory": {"docs/specs", "planning", func(t *testing.T) string {
			repo := seedInterruptedInit(t)
			if err := os.Mkdir(filepath.Join(repo, "docs"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(filepath.Join(repo, "specs"), filepath.Join(repo, "docs", "specs")); err != nil {
				t.Fatal(err)
			}
			return repo
		}},
		"state of layout 2 without specs": {"specs", "planning", func(t *testing.T) string {
			return seedInterruptedInit(t, "specs")
		}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := tt.seed(t)
			writeFile(t, markerFile(repo), "layout_version: 1\nspecs_dir: "+tt.specs+"\nplanning_dir: "+tt.planning+"\n")
			before := snapshotTree(t, repo)
			preview, err := interruptedService(t, repo).Init(InitInput{})
			if err != nil {
				t.Fatal(err)
			}
			if preview.Validation == nil || !preview.Validation.Valid {
				t.Fatalf("preview validation = %+v", preview.Validation)
			}
			if after := snapshotTree(t, repo); !maps.Equal(after, before) {
				t.Fatalf("the preview wrote %v", addedPaths(before, after))
			}
			applied, err := interruptedService(t, repo).Init(InitInput{Apply: true, ConfirmQuiescent: true})
			if err != nil {
				t.Fatal(err)
			}
			after := snapshotTree(t, repo)
			for _, write := range preview.Writes {
				if _, exists := after[filepath.FromSlash(write.Path)]; !exists {
					t.Errorf("the preview names %s, which the upgrade did not write", write.Path)
				}
			}
			if len(applied.Writes) != len(preview.Writes) {
				t.Errorf("writes = %v, previewed %v", applied.Writes, preview.Writes)
			}
			requireValidLayout(t, repo, 2)
		})
	}
}

func TestInitNamesTheStepForAStateThatDoesNotFitItsMarker(t *testing.T) {
	t.Parallel()

	repo := seedInterruptedInit(t)
	writeFile(t, markerFile(repo), "layout_version: 1\nspecs_dir: specs\nplanning_dir: planning\n")
	_, err := interruptedService(t, repo).Init(InitInput{WithSkills: true, SkillVersion: "v9.9.9"})
	if err == nil || !strings.Contains(err.Error(), "run taskrail init without --with-skills") {
		t.Errorf("init --with-skills = %v", err)
	}

	writeFile(t, markerFile(repo), layout2Marker("committed", "docs/specs", "planning"))
	if _, err := interruptedService(t, repo).Init(InitInput{}); err == nil || !strings.Contains(err.Error(), "move the spec to docs/specs") {
		t.Errorf("init without the spec = %v", err)
	}
	writeFile(t, filepath.Join(repo, "docs", "specs", "v0.1.0.md"), starterSpecV010())
	_, err = interruptedService(t, repo).Init(InitInput{})
	if err == nil || !strings.Contains(err.Error(), "run taskrail spec activate v0.1.0") {
		t.Fatalf("init = %v", err)
	}
	if _, err := interruptedService(t, repo).ActivateSpec("v0.1.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := interruptedService(t, repo).Init(InitInput{}); err != nil {
		t.Fatal(err)
	}
	requireValidLayout(t, repo, 2)
}
