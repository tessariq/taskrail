package taskrail

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Each case stages what a conflict child left. Git quotes the non-ASCII letter of
// the planning directory, and its space would split whitespace-separated output
// (T-583).
func TestParallelReplayedPlanAcceptsOnlyTheReplay(t *testing.T) {
	repo, _ := loopFixture(t)
	const planning = "my pläne"
	if err := os.Rename(filepath.Join(repo, "planning"), filepath.Join(repo, planning)); err != nil {
		t.Fatal(err)
	}
	config := ".taskrail/config.yml"
	writeFile(t, filepath.Join(repo, config), strings.Replace(readFileString(t, filepath.Join(repo, config)), "planning_dir: planning", "planning_dir: "+planning, 1))
	const taskText = "first line\nsecond line\n"
	task, state := planning+"/tasks/T-001-ready.md", planning+"/STATE.md"
	writeFile(t, filepath.Join(repo, task), taskText)
	const image = "specs/image.png"
	writeFile(t, filepath.Join(repo, image), "\x00\r\n")
	writeFile(t, filepath.Join(repo, ".gitattributes"), "* -text\n")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "rename planning directory")
	projected := readFileString(t, filepath.Join(repo, state))
	stage := func(file, info, content string) (object string) {
		t.Helper()
		if info != "" {
			hash := exec.Command("git", "-C", repo, "hash-object", "-w", "--stdin")
			hash.Stdin = strings.NewReader(content)
			output, err := hash.Output()
			if err != nil {
				t.Fatal(err)
			}
			object = strings.TrimSpace(string(output))
			info = strings.Replace(info, "OBJECT", object, 1)
		} else {
			info = "0 " + strings.Repeat("0", 40)
		}
		update := exec.Command("git", "-C", repo, "update-index", "--index-info")
		update.Stdin = strings.NewReader(info + "\t" + file + "\n")
		if output, err := update.CombinedOutput(); err != nil {
			t.Fatalf("stage %s: %v %s", file, err, output)
		}
		return object
	}

	stage(state, "", "")
	stage(state, "100644 OBJECT 2", projected)
	stage(state, "100644 OBJECT 3", "worker state\n")
	service, err := prepareParallelSemanticConflict(repo)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := readParallelReplayedPlan(service)
	if err != nil {
		t.Fatalf("a conflict in STATE.md reached the child: %v", err)
	}
	const regular = "100644 OBJECT"
	for name, tc := range map[string]struct {
		file, info, content string
		rejected            bool
	}{
		"task text":               {task, regular, taskText + "third line\n", true},
		"task deleted":            {task, "", "", true},
		"task mode":               {task, "100755 OBJECT", taskText, true},
		"binary line endings":     {image, regular, "\x00\n", true},
		"file added":              {planning + "/EXTRA.md", regular, "extra\n", true},
		"directory in other case": {"My Pläne/tasks/T-002-ready.md", regular, taskText, true},
		"spec":                    {"specs/v0.1.0.md", regular, "# Spec\n", true},
		"config":                  {config, regular, "layout_version: 2\n", true},
		"prompt added":            {".taskrail/prompts/task-implementation.md", regular, "prompt\n", true},
		"line endings":            {task, regular, strings.ReplaceAll(taskText, "\n", "\r\n"), false},
		"projected state":         {state, "120000 OBJECT", "elsewhere", false},
		"product file":            {planning + ".md", regular, "product\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			runGit(t, repo, "read-tree", "HEAD")
			stage(tc.file, tc.info, tc.content)
			writeFile(t, filepath.Join(repo, state), "child state\n")
			err := plan.requireUnchanged()
			if tc.rejected && (err == nil || !strings.HasSuffix(err.Error(), "changed: "+tc.file)) || !tc.rejected && err != nil {
				t.Fatalf("verdict = %v, want rejection of %s: %t", err, tc.file, tc.rejected)
			}
			if !tc.rejected && (gitOutput(t, repo, "diff", "--cached", "--name-only", "--", state) != "" || readFileString(t, filepath.Join(repo, state)) != projected) {
				t.Fatal("the child's STATE.md was kept")
			}
		})
	}

	// Replace refs would show an edited task as unedited, and STATE.md as edited.
	runGit(t, repo, "read-tree", "HEAD")
	edited := stage(task, regular, "edited\n")
	runGit(t, repo, "replace", edited, gitOutput(t, repo, "rev-parse", "HEAD:"+task))
	runGit(t, repo, "replace", gitOutput(t, repo, "rev-parse", "HEAD:"+state), edited)
	if err := plan.requireUnchanged(); err == nil {
		t.Fatal("a replace ref hid an edited task")
	}
	runGit(t, repo, "read-tree", "HEAD")
	if err := plan.requireUnchanged(); err != nil || readFileString(t, filepath.Join(repo, state)) != projected {
		t.Fatalf("a replace ref reached STATE.md: %v", err)
	}

	runGit(t, repo, "read-tree", "HEAD")
	stage(task, "", "")
	stage(task, "100644 OBJECT 2", taskText)
	stage(task, "100644 OBJECT 3", "other\n")
	if _, err := readParallelReplayedPlan(newTestService(t, repo, time.Now())); err == nil || !strings.HasSuffix(err.Error(), "may not resolve: "+task) {
		t.Fatalf("conflict in a task file = %v, want a rejection that names it", err)
	}
}
