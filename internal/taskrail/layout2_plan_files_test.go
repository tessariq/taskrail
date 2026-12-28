package taskrail

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tessariq/taskrail/internal/repotx"
)

// requireUpgradeRefusal checks that preview and apply both refuse with wants, and that
// neither writes anything. It returns the message.
func requireUpgradeRefusal(t *testing.T, repo string, wants ...string) string {
	t.Helper()
	var message string
	for _, in := range []InitInput{{}, {Apply: true, ConfirmQuiescent: true, DropContinuationNotes: true}} {
		before := treeDigest(t, repo)
		result, err := layout1Service(t, repo).Init(in)
		if err == nil {
			t.Fatalf("init reported %s, want a refusal that names %q", result.Outcome, wants)
		}
		if code := MachineFailureFor(err).Code; code != MachineCodeRepositoryInvalid {
			t.Errorf("code = %s", code)
		}
		message = err.Error()
		for _, want := range wants {
			if !strings.Contains(message, want) {
				t.Errorf("error %q does not contain %s", message, want)
			}
		}
		if after := treeDigest(t, repo); after != before {
			t.Error("the refusal wrote files")
		}
	}
	return message
}

func applyUpgrade(t *testing.T, repo string) {
	t.Helper()
	hasNotes := exists(filepath.Join(repo, "planning", "STATE.md"))
	if _, err := layout1Service(t, repo).Init(InitInput{Apply: true, ConfirmQuiescent: true, DropContinuationNotes: hasNotes}); err != nil {
		t.Fatal(err)
	}
	requireValidLayout(t, repo, 2)
}

// v0.4.0 accepts a plan behind links, but no writer of layout 2 does (T-602).
func TestLinkedPlanFiles(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		link        string
		outside     bool // of the repository
		legacyValid bool // whether validate accepts it on layout 1, which every version can read
		writes      bool // whether the writers of layout 2 accept it
	}{
		"index of the specs":         {link: "specs/README.md", legacyValid: true},
		"active spec":                {link: "specs/v0.1.0.md"},
		"spec that a task refers to": {link: "specs/v0.0.9.md", legacyValid: true},
		"directory of the tasks":     {link: "planning/tasks", legacyValid: true, writes: true},
		"directory outside":          {link: "specs/old", outside: true, legacyValid: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := seedLayout1Repo(t)
			writeFile(t, filepath.Join(repo, "specs", "v0.0.9.md"), "# Old\n\n## Summary\n")
			writeTask(t, repo, "T-001-example", "Example", "todo", "high", "specs/v0.1.0.md#summary", nil)
			writeTask(t, repo, "T-002-old", "Old", "todo", "high", "specs/v0.0.9.md#summary", nil)
			writeFile(t, filepath.Join(repo, "specs", "old", "v0.0.1.md"), "# Older\n\n## Summary\n")
			writeTask(t, repo, "T-003-older", "Older", "todo", "high", "specs/old/v0.0.1.md#summary", nil)
			link, target := filepath.Join(repo, filepath.FromSlash(tt.link)), filepath.Join(t.TempDir(), path.Base(tt.link))
			if !tt.outside {
				target = filepath.Join(repo, "real", path.Base(tt.link))
				if err := os.Mkdir(filepath.Dir(target), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Rename(link, target); err != nil {
				t.Fatal(err)
			}
			if info, err := os.Stat(target); err != nil {
				t.Fatal(err)
			} else if info.IsDir() {
				linkDirectory(t, link, target)
			} else if err := os.Symlink(target, link); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}

			if validation, err := layout1Service(t, repo).Validate(); err != nil || validation.Valid != tt.legacyValid {
				t.Errorf("layout 1 validate = %+v, %v; want valid %v", validation, err, tt.legacyValid)
			}
			requireUpgradeRefusal(t, repo, tt.link+" is a link to ", "put a copy")

			marker, state := readFileString(t, markerFile(repo)), readFileString(t, filepath.Join(repo, "planning", "STATE.md"))
			markCurrentLayout(t, repo)
			validation, err := layout1Service(t, repo).Validate()
			if err != nil || validation.Valid != tt.writes || !tt.writes && len(validation.Violations) != 1 {
				t.Errorf("layout 2 validate = %+v, %v; want valid %v", validation, err, tt.writes)
			}
			if _, err := layout1Service(t, repo).Next(); (err == nil) != tt.writes {
				t.Errorf("next = %v; want success %v", err, tt.writes)
			}
			// It refuses findings of validate itself, but leaves the new ones to its transaction.
			_, err = layout1Service(t, repo).EditDependency(EditDependencyInput{TaskID: "T-001-example", DependencyID: "T-002-old", Operation: DependencyAdd})
			if (err == nil) != tt.writes || err != nil && tt.legacyValid && MachineFailureFor(err).Code != MachineCodeRepositoryInvalid {
				t.Errorf("dependency add = %v; want success %v", err, tt.writes)
			}
			writeFile(t, markerFile(repo), marker)
			writeFile(t, filepath.Join(repo, "planning", "STATE.md"), state)

			// The step of the message.
			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(target, link); err != nil {
				t.Fatal(err)
			}
			applyUpgrade(t, repo)
		})
	}
}

// Go does not follow a Windows junction where it follows a symlink, so a writer took this
// directory for one of the repository, and wrote there.
func TestWriterRefusesATasksDirectoryOutside(t *testing.T) {
	t.Parallel()
	repo, outside := seedLayout1Repo(t), filepath.Join(t.TempDir(), "tasks")
	markCurrentLayout(t, repo)
	writeTask(t, repo, "T-001-example", "Example", "todo", "high", "specs/v0.1.0.md#summary", nil)
	tasks := filepath.Join(repo, "planning", "tasks")
	if err := os.Rename(tasks, outside); err != nil {
		t.Fatal(err)
	}
	linkDirectory(t, tasks, outside)
	before := treeDigest(t, outside)

	_, err := layout1Service(t, repo).CreateTask(CreateTaskInput{Title: "New", Slug: "new", SpecRef: "specs/v0.1.0.md#summary"})
	var refusal *repotx.Error
	if !errors.As(err, &refusal) || refusal.Kind != repotx.KindOutsideRepository {
		t.Errorf("task new = %v, want a refusal of the directory outside", err)
	}
	if treeDigest(t, outside) != before {
		t.Error("task new wrote outside the repository")
	}
}

func TestUpgradeNamesABrokenLink(t *testing.T) {
	t.Parallel()
	const link = "planning/tasks/T-001-example.md"
	repo := seedLayout1Repo(t)
	if err := os.Symlink("absent.md", filepath.Join(repo, filepath.FromSlash(link))); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	requireUpgradeRefusal(t, repo, link+` is a link to "absent.md"`)
}

var (
	printedGitCommand = regexp.MustCompile("`git ([^`]+)`")
	shellArgument     = regexp.MustCompile(`"[^"]*"|[^" ]+`)
)

// The upgrade creates the files that an unused project lacks (T-594), so it has to tell
// a new plan from one that is only missing in the worktree (T-602).
func TestUpgradeRefusesAPlanThatGitStillHas(t *testing.T) {
	t.Parallel()

	const state, first, second = "planning/STATE.md", "planning/tasks/T-001-example.md", "planning/tasks/T-002-other.md"
	const edited = "next_action: An edit that is only staged"
	git := func(args ...string) func(*testing.T, string) {
		return func(t *testing.T, repo string) { runGit(t, repo, args...) }
	}
	tests := map[string]struct {
		lose  func(t *testing.T, repo string)
		names []string
		keeps string // what the restored state must contain
	}{
		"deleted with staged edits": {lose: func(t *testing.T, repo string) {
			name := filepath.Join(repo, filepath.FromSlash(state))
			writeFile(t, name, strings.Replace(readFileString(t, name), "next_action: Start the next task", edited, 1))
			runGit(t, repo, "add", "-A")
			if err := os.RemoveAll(filepath.Join(repo, "planning")); err != nil {
				t.Fatal(err)
			}
		}, names: []string{state, first, second}, keeps: edited},
		"removed from the index": {lose: git("rm", "-r", "-q", "planning"), names: []string{state, first, second}},
		"sparse checkout":        {lose: git("sparse-checkout", "set", "--cone", "specs", ".taskrail"), names: []string{state, first, second}},
		"sparse checkout by patterns, with an artifact left": {lose: func(t *testing.T, repo string) {
			// Without git sparse-checkout, no setting says that these are patterns.
			runGit(t, repo, "config", "core.sparseCheckout", "true")
			writeFile(t, filepath.Join(repo, ".git", "info", "sparse-checkout"), "/*\n!/planning/tasks/\n")
			runGit(t, repo, "read-tree", "-m", "-u", "HEAD")
			writeFile(t, filepath.Join(repo, "planning", "artifacts", "report.md"), "ignored\n")
		}, names: []string{first, second}},
		"some files, each lost in another way": {lose: func(t *testing.T, repo string) {
			runGit(t, repo, "rm", "-q", first)
			if err := os.Remove(filepath.Join(repo, filepath.FromSlash(second))); err != nil {
				t.Fatal(err)
			}
			name := filepath.Join(repo, filepath.FromSlash(state))
			writeFile(t, name, strings.Replace(readFileString(t, name), "next_action: Start the next task", edited, 1))
		}, names: []string{first, second}, keeps: edited},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := committedLayout1Repo(t)
			tt.lose(t, repo)
			message := requireUpgradeRefusal(t, repo, tt.names...)
			commands := printedGitCommand.FindAllStringSubmatch(message, -1)
			if len(commands) == 0 {
				t.Fatalf("%q has no command", message)
			}
			for _, command := range commands {
				var args []string
				for _, arg := range shellArgument.FindAllString(command[1], -1) {
					args = append(args, strings.Trim(arg, `"`))
				}
				runGit(t, repo, args...)
			}
			for _, name := range []string{state, first, second, "planning/NOTES.md"} {
				if !exists(filepath.Join(repo, filepath.FromSlash(name))) {
					t.Errorf("%q did not restore %s", commands, name)
				}
			}
			if !strings.Contains(readFileString(t, filepath.Join(repo, filepath.FromSlash(state))), tt.keeps) {
				t.Errorf("%q lost an edit of %s", commands, state)
			}
			applyUpgrade(t, repo)
		})
	}

	// Each command that these names or this file could lead to would do harm.
	for name, lost := range map[string]string{
		"a name that Git reads as a pattern":   "planning/plan[1].md",
		"a name that ends a PowerShell string": "planning/plan\u201c.md",
		"a file in place of a directory":       "planning/old/plan.md",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := committedLayout1Repo(t)
			writeFile(t, filepath.Join(repo, filepath.FromSlash(lost)), "one\n")
			runGit(t, repo, "add", "-A")
			for _, name := range []string{lost, first} {
				if err := os.Remove(filepath.Join(repo, filepath.FromSlash(name))); err != nil {
					t.Fatal(err)
				}
			}
			if dir := path.Dir(lost); dir != "planning" {
				if err := os.Remove(filepath.Join(repo, filepath.FromSlash(dir))); err != nil {
					t.Fatal(err)
				}
				writeFile(t, filepath.Join(repo, filepath.FromSlash(dir)), "mine\n")
			}
			if message := requireUpgradeRefusal(t, repo, first, "restore them with Git"); printedGitCommand.MatchString(message) {
				t.Errorf("%q prints a command", message)
			}
		})
	}
	t.Run("removed in a commit", func(t *testing.T) {
		t.Parallel()
		repo := committedLayout1Repo(t)
		runGit(t, repo, "rm", "-r", "-q", "planning")
		runGit(t, repo, "commit", "-q", "-m", "start over")
		applyUpgrade(t, repo)
	})
	t.Run("Git cannot answer", func(t *testing.T) {
		t.Parallel()
		repo := committedLayout1Repo(t)
		writeFile(t, filepath.Join(repo, ".git", "index"), "damaged")
		if _, err := layout1Service(t, repo).Init(InitInput{}); err != nil {
			t.Errorf("upgrade of a complete plan: %v", err)
		}
		if err := os.RemoveAll(filepath.Join(repo, "planning")); err != nil {
			t.Fatal(err)
		}
		requireUpgradeRefusal(t, repo, state, "git status")
	})
}

func committedLayout1Repo(t *testing.T) string {
	t.Helper()
	repo := realGitRepo(t)
	seedFixtureTree(t, repo)
	writeFile(t, markerFile(repo), "layout_version: 1\nspecs_dir: specs\nplanning_dir: planning\n")
	writeFile(t, filepath.Join(repo, "planning", "NOTES.md"), "mine\n")
	writeTask(t, repo, "T-001-example", "Example", "todo", "high", "specs/v0.1.0.md#summary", nil)
	writeTask(t, repo, "T-002-other", "Other", "todo", "high", "specs/v0.1.0.md#summary", nil)
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-q", "-m", "plan")
	return repo
}
