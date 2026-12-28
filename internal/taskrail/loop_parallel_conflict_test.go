package taskrail

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoopExecuteParallelConflictBoundary(t *testing.T) {
	binary := buildTaskrailExecutable(t)
	previous := loopExecutablePath
	loopExecutablePath = func() (string, error) { return binary, nil }
	t.Cleanup(func() { loopExecutablePath = previous })
	// With rerere on, the first commit in each clone creates MERGE_RR (T-584).
	config := filepath.Join(t.TempDir(), "gitconfig")
	writeFile(t, config, "[rerere]\n\tenabled = true\n")
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, mode := range []string{"commit", "move-head", "unmerged", "invalid", "unstaged", "git-state", "resolve", "git-dir"} {
		t.Run(mode, func(t *testing.T) {
			clearLoopChildEnvironment(t)
			t.Setenv("GO_WANT_LOOP_CHILD", "1")
			repo, svc := loopFixture(t)
			for _, id := range []string{"T-001-ready", "T-002-ready", "T-003-ready"} {
				writeTask(t, repo, id, id, "todo", "high", "specs/v0.1.0.md#summary", nil)
				setLoopPolicy(t, repo, id, "allow", "independent work")
			}
			// Preserve exact fixture bytes regardless of the host's checkout conversion.
			writeFile(t, filepath.Join(repo, ".gitattributes"), "shared.txt text eol=lf\nindependent.txt text eol=lf\n")
			writeFile(t, filepath.Join(repo, "shared.txt"), "base\n")
			// Mode "invalid" leaves an ignored file that also invalidates T-003
			// unless rollback removes it.
			writeFile(t, filepath.Join(repo, ".gitignore"), "*.tsv\n")
			runGit(t, repo, "add", ".")
			runGit(t, repo, "commit", "-m", "prepare conflict batch")
			helper, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			workspaceRoot := t.TempDir()
			// Windows Chmod cannot satisfy the explicit workspace's Unix mode guard.
			// Use the default workspace path, but retain test-owned cleanup.
			for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
				t.Setenv(name, workspaceRoot)
			}
			check := passingLoopCheck(t)
			if mode == "git-dir" {
				exportSourceGitDir(t, svc)
			}
			report, err := svc.LoopExecute(context.Background(), LoopInvocation{MaxIterations: 3, Parallel: 3, Check: check, CloneDepth: "full", KeepWorkspaces: "always",
				Child: []string{helper, "-test.run=^TestLoopLaunchChildHelper$", "--", "parallel-conflict-worker", mode}})
			if err != nil {
				t.Fatal(err)
			}
			encoded, _ := json.MarshalIndent(report, "", "  ")
			wantOutcome, wantChild, wantShared := "batch_partial", "fail", "T-001-ready\n"
			wantTasks := "T-001-ready,T-003-ready"
			resolved := mode == "resolve" || mode == "git-state" || mode == "git-dir"
			if resolved {
				wantOutcome, wantChild, wantShared = "batch_pass", "pass", "T-002-ready\n"
				wantTasks = "T-001-ready,T-002-ready,T-003-ready"
			}
			// Three workers ran; the conflict and aggregate children are no task attempts.
			if report.Outcome != wantOutcome || report.IterationsCompleted != 3 || report.Parallel == nil {
				t.Fatalf("report = %s", encoded)
			}
			batch := report.Parallel
			if strings.Join(batch.Delivery.PublishedTasks, ",") != wantTasks {
				t.Fatalf("published tasks = %s", encoded)
			}
			children := batch.Integration.Children
			if len(children) != 2 || children[0].Role != "conflict_resolution" || children[0].Outcome != wantChild || children[0].TaskID == nil || *children[0].TaskID != "T-002-ready" || children[0].BoundHead != *batch.Workers[0].IntegratedCommit || children[1].Outcome != "pass" {
				t.Fatalf("children = %s", encoded)
			}
			for _, child := range children {
				if child.Child.ExitCode == nil || *child.Child.ExitCode != 0 {
					t.Fatalf("expected successful subprocess, got %+v", child)
				}
			}
			if reason := map[string]string{"invalid": "AUTONOMY.tsv", "unstaged": "not staged: planning/tasks/T-003-ready.md, specs/unstaged.md"}[mode]; reason != "" {
				if rejected := batch.Workers[1].Violations; len(rejected) != 1 || rejected[0].Code != "integration_failed" || !strings.Contains(rejected[0].Message, reason) {
					t.Fatalf("rejected candidate lacks %q: %s", reason, encoded)
				}
			}
			for _, root := range []string{repo, *batch.Integration.Workspace} {
				data, err := os.ReadFile(filepath.Join(root, "shared.txt"))
				if err != nil || string(data) != wantShared {
					t.Fatalf("%s shared bytes = %q, %v; report %s", root, data, err, encoded)
				}
				data, err = os.ReadFile(filepath.Join(root, "independent.txt"))
				if err != nil || string(data) != "T-003-ready\n" {
					t.Fatalf("later candidate bytes = %q, %v", data, err)
				}
				if status, err := gitCommand(root, "status", "--porcelain"); err != nil || status != "" {
					t.Fatalf("dirty integration/source: %s, %v", status, err)
				}
				head, err := gitCommand(root, "rev-parse", "HEAD")
				if err != nil || strings.TrimSpace(head) != *batch.Integration.Head {
					t.Fatalf("head = %q, %v", head, err)
				}
			}
			tasks, err := svc.loadTasks()
			if err != nil {
				t.Fatal(err)
			}
			for _, task := range tasks {
				want := "completed"
				if task.Frontmatter.ID == "T-002-ready" && !resolved {
					want = "todo"
				}
				if task.Frontmatter.Status != want {
					t.Fatalf("task %s status = %s, want %s", task.Frontmatter.ID, task.Frontmatter.Status, want)
				}
			}
			if resolved {
				for i, worker := range batch.Workers {
					if subject := gitOutput(t, repo, "show", "-s", "--format=%s", *worker.IntegratedCommit); subject != "complete "+worker.Task.TaskID {
						t.Fatalf("commit %d subject = %q", i, subject)
					}
				}
				if fileExists(filepath.Join(repo, "hooked.txt")) {
					t.Fatalf("a child's hook changed the published tree: %s", encoded)
				}
			} else {
				parent, err := gitCommand(repo, "rev-parse", *batch.Workers[2].IntegratedCommit+"^")
				if err != nil || strings.TrimSpace(parent) != children[0].BoundHead {
					t.Fatalf("later parent %q != rollback head %s: %v", parent, children[0].BoundHead, err)
				}
			}
		})
	}
}

// exportSourceGitDir points Git at the source as a hook or wrapper can, and
// requires the source to be unchanged once every candidate is integrated (T-476).
func exportSourceGitDir(t *testing.T, svc *Service) {
	t.Helper()
	before, err := svc.loopCheckSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	reached := false
	testHookBeforeParallelAggregate = func() {
		reached = true
		if after, err := svc.loopCheckSnapshot(); err != nil || !reflect.DeepEqual(before, after) {
			t.Errorf("source changed before publication: %v", err)
		}
	}
	t.Cleanup(func() {
		testHookBeforeParallelAggregate = nil
		if !reached {
			t.Error("batch stopped before the aggregate child")
		}
	})
	t.Setenv("GIT_DIR", svc.paths.GitDir)
}
