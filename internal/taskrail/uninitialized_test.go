package taskrail

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Advice to run init is safe only where Taskrail left nothing behind (T-508).
func TestInitAdviceFollowsTaskrailTraces(t *testing.T) {
	const (
		fresh       = "repository is not initialized; run taskrail init, or taskrail init --local"
		conditional = "if Taskrail created it, restore the missing files; otherwise run taskrail init"
		damaged     = "read state file planning/STATE.md"
		leftover    = "deleted, for example by git clean -fdx; if a plan is missing here, restore .taskrail first; otherwise run taskrail init --local"
	)
	leaveExclusion := func(extra string) func(*testing.T, string) {
		return func(t *testing.T, root string) {
			t.Helper()
			exclude, err := localExcludeCandidate(nil)
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(root, ".git", "info", "exclude"), string(exclude)+extra)
		}
	}
	write := func(name string) func(*testing.T, string) {
		return func(t *testing.T, root string) {
			t.Helper()
			writeFile(t, filepath.Join(root, filepath.FromSlash(name)), "text\n")
		}
	}
	commit := func(t *testing.T, root string) {
		t.Helper()
		runGit(t, root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false",
			"commit", "--quiet", "--no-verify", "--allow-empty", "-m", "commit")
	}
	for _, test := range []struct {
		name  string
		setup func(*testing.T, string)
		want  string
	}{
		{"new", func(*testing.T, string) {}, fresh},
		{"own specs", write("specs/api.md"), conditional},
		{"own planning", write("planning/roadmap.md"), conditional},
		{"marker ignored by a rule of the project", func(t *testing.T, root string) {
			t.Helper()
			writeFile(t, filepath.Join(root, ".gitignore"), ".taskrail/\n")
		}, "taskrail init does not work yet: Git ignores .taskrail/config.yml"},
		{"tasks left", write("planning/tasks/T-001.md"), damaged},
		{"reviews left", write("planning/reviews/workflow/INDEX.json"), damaged},
		{"prompt replacement left", write(".taskrail/prompts/v1/task-review.md"), damaged},
		{"tracked marker deleted", func(t *testing.T, root string) {
			t.Helper()
			write(".taskrail/config.yml")(t, root)
			runGit(t, root, "add", ".taskrail")
			if err := os.RemoveAll(filepath.Join(root, ".taskrail")); err != nil {
				t.Fatal(err)
			}
		}, damaged},
		{"committed marker removed from the index", func(t *testing.T, root string) {
			t.Helper()
			write(".taskrail/config.yml")(t, root)
			runGit(t, root, "add", ".taskrail")
			commit(t, root)
			runGit(t, root, "rm", "-r", "--quiet", ".taskrail")
		}, damaged},
		{"tracked state deleted while GIT_DIR names another worktree", func(t *testing.T, root string) {
			t.Helper()
			commit(t, root)
			runGit(t, root, "worktree", "add", "--quiet", "--detach", filepath.Join(t.TempDir(), "other"))
			write("planning/STATE.md")(t, root)
			runGit(t, root, "add", "planning")
			if err := os.RemoveAll(filepath.Join(root, "planning")); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GIT_DIR", filepath.Join(root, ".git", "worktrees", "other"))
		}, damaged},
		{"unreadable index", write(".git/index"), damaged},
		{"local exclusion left", leaveExclusion(""), leftover},
		{"local exclusion left beside own specs", func(t *testing.T, root string) {
			t.Helper()
			leaveExclusion("")(t, root)
			write("specs/api.md")(t, root)
		}, "works only while specs and planning hold no files"},
		{"local exclusion left and changed", leaveExclusion(".taskrail/local/\n"), damaged},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			runGit(t, root, "init", "--quiet")
			test.setup(t, root)
			svc, err := NewService(root)
			if err != nil {
				t.Fatal(err)
			}
			// Commands that read what is left of a damaged repository must still run.
			if passes := svc.RequireInitialized() == nil; passes != (test.want == damaged) {
				t.Errorf("RequireInitialized passes = %v", passes)
			}
			_, statusErr := svc.Status()
			_, importErr := svc.PreviewReviewedImport(ReviewedImportInput{}) // needs the current layout
			for command, err := range map[string]error{"status": statusErr, "reviewed import": importErr} {
				if err == nil || MachineFailureFor(err).Code != MachineCodeNotInitialized || !strings.Contains(err.Error(), test.want) || strings.Contains(err.Error(), "is not used in") {
					t.Errorf("%s = %v, want not_initialized with %q", command, err, test.want)
				}
			}
			if refusal := map[string]string{
				"tracked marker deleted":                  "Git tracks local destination .taskrail/config.yml",
				"committed marker removed from the index": "Git index contains local destination .taskrail/config.yml",
				"unreadable index":                        "inspect Git index",
			}[test.name]; refusal != "" {
				if _, err := svc.Init(InitInput{Local: true}); err == nil || !strings.Contains(err.Error(), refusal) {
					t.Errorf("init --local = %v, want a refusal with %q", err, refusal)
				}
			}
		})
	}
}

// A loop child can remove Taskrail from under a running coordinator.
func TestInitAdviceIsNotGivenAfterTheMarkerIsRemoved(t *testing.T) {
	root := t.TempDir()
	runGit(t, root, "init", "--quiet")
	writeFile(t, markerPath(root), layout2Marker("committed", "specs", "planning"))
	svc, err := NewService(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, taskrailConfigDir)); err != nil {
		t.Fatal(err)
	}
	if err := svc.RequireInitialized(); err != nil {
		t.Errorf("a repository that lost its marker was called new: %v", err)
	}
}
