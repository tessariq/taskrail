package taskrail

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tessariq/taskrail/internal/durabletx"
	"github.com/tessariq/taskrail/internal/repolock"
)

// seedReplacedMarker leaves what a switch to a branch with a committed plan leaves: a
// tracked committed marker beside a complete, ignored local plan (T-536).
func seedReplacedMarker(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	initLocalGitRepo(t, root)
	exclude, err := localExcludeCandidate(nil)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, ".git", "info", "exclude"), string(exclude))
	writeFile(t, markerPath(root), layout2Marker("committed", "specs", "planning"))
	runGit(t, root, "add", "-f", ".taskrail/config.yml")
	local := filepath.Join(root, ".taskrail", "local")
	writeFile(t, filepath.Join(local, "runtime", "origin.json"),
		`{"schema_version":1,"worktree_root":"/w","git_common_dir":"/w/.git","branch":null,"head":null,"initialized_at":"2026-12-27T00:00:00Z"}`)
	writeFile(t, filepath.Join(local, "specs", "v0.1.0.md"), "spec")
	writeFile(t, filepath.Join(local, "planning", "STATE.md"), "state")
	writeFile(t, filepath.Join(local, "planning", "tasks", "T-001-local.md"), "task")
	return root
}

// Steps are safe only where the evidence shows that Git caused the refusal.
func TestMixedStateNamesStepsOnlyAfterAReplacedMarker(t *testing.T) {
	t.Parallel()
	type step func(*testing.T, string)
	write := func(name, body string) step {
		return func(t *testing.T, root string) {
			t.Helper()
			writeFile(t, filepath.Join(root, filepath.FromSlash(name)), body)
		}
	}
	remove := func(name string) step {
		return func(t *testing.T, root string) {
			t.Helper()
			if err := os.RemoveAll(filepath.Join(root, filepath.FromSlash(name))); err != nil {
				t.Fatal(err)
			}
		}
	}
	git := func(args ...string) step {
		return func(t *testing.T, root string) {
			t.Helper()
			runGit(t, root, args...)
		}
	}
	copyAside := func(t *testing.T, root string) {
		t.Helper()
		if err := os.CopyFS(filepath.Join(root, ".git", savedLocalPlanName), os.DirFS(filepath.Join(root, ".taskrail", "local"))); err != nil {
			t.Fatal(err)
		}
	}
	const marker = ".taskrail/config.yml"
	const state = ".taskrail/local/planning/STATE.md"
	untrack := git("rm", "--quiet", "--cached", marker)
	localMarker := write(marker, layout2Marker("local", "specs", "planning"))
	for _, test := range []struct {
		name  string
		setup []step
		want  string // empty for a plain refusal
	}{
		{"marker replaced", nil, "/.git/taskrail-local-plan'`"},
		{"earlier plan still set aside", []step{write(".git/taskrail-local-plan-2/a", "")}, "/.git/taskrail-local-plan-3'`"},
		{"artifacts set aside but new ones there", []step{write(".git/taskrail-committed-artifacts/a", ""), write("planning/artifacts/b", "")}, "by hand"},
		{"older artifacts also set aside", []step{write(".git/taskrail-committed-artifacts/a", ""), write(".git/taskrail-committed-artifacts-2/a", "")}, `are in ["`},
		{"marker removed", []step{untrack, remove(marker)}, "'storage_mode: local'"},
		{"marker removed with its review rounds", []step{untrack, remove(marker)}, "implementation_review_max_rounds to the default 1"},
		{"incomplete copy of a plan that was set aside", []step{untrack, remove(marker), copyAside, remove(state)}, "keep the complete one as .taskrail/local"},
		{"only origin left of a plan that was set aside", []step{untrack, remove(marker), copyAside, remove(".taskrail/local/planning"), remove(".taskrail/local/specs")}, "keep the complete one as .taskrail/local"},
		{"incomplete copy left after setting the plan aside", []step{copyAside, remove(state)}, "keep the complete one in the Git directory under that name"},
		{"marker and exclusion removed", []step{untrack, remove(marker), remove(".git/info/exclude")}, "/.git/info/exclude'"},
		{"exclusion changed", []step{untrack, remove(marker), write(".git/info/exclude", ".taskrail/local/\n")}, "first fix this"},
		{"exclusion narrowed by a promotion", []step{untrack, remove(marker), write(".git/info/exclude", localExcludeBegin+"\n.taskrail/local/planning/artifacts/\n.taskrail/local/runtime/\n"+localExcludeEnd+"\n")}, "delete the lines .taskrail/local/planning/artifacts/ and .taskrail/local/runtime/ from it"},
		{"lock held beside an incomplete copy", []step{untrack, remove(marker), copyAside, remove(".taskrail/local/planning"), remove(".taskrail/local/specs"), write(".git/taskrail/mutation.lock", "{")}, "taskrail lock status"},
		{"lock held", []step{write(".git/taskrail/mutation.lock", "{")}, "taskrail lock status"},
		{"recovery pending", []step{write(".git/taskrail/transactions/notes.txt", "")}, "recovery is pending"},
		{"recovery pending beside an incomplete plan", []step{remove(state), write(".git/taskrail/transactions/notes.txt", "")}, "recovery is pending"},
		{"untracked committed marker", []step{untrack}, ""},
		{"marker deleted but tracked", []step{remove(marker)}, ""},
		{"local plan without a state file", []step{remove(state)}, ""},
		{"marker removed beside committed files", []step{untrack, remove(marker), write("planning/tasks/T-001.md", "")}, ""},
		{"local marker beside untracked artifacts", []step{untrack, localMarker, write("planning/artifacts/a", "")}, "run `test -z \"$(git -C"},
		{"local marker beside committed files", []step{untrack, localMarker, write("specs/v1.md", "")}, ""},
		{"local marker beside a leftover temporary file", []step{untrack, localMarker, write("planning/.taskrail-durable-0123456789abcdef0123456789abcdef", "")}, "planning/.taskrail-durable-0123456789abcdef0123456789abcdef\"]; make sure"},
		{"local marker beside tracked artifacts", []step{untrack, localMarker, write("planning/artifacts/a", ""), git("add", "planning")}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root := seedReplacedMarker(t)
			for _, step := range test.setup {
				step(t, root)
			}
			svc, err := NewService(root)
			if err == nil {
				err = svc.RequireInitialized()
			}
			if err == nil {
				t.Fatal("the worktree was accepted")
			}
			if test.want == "" && (!strings.HasPrefix(err.Error(), "mixed committed/local Taskrail state at ") || strings.Contains(err.Error(), ";")) {
				t.Errorf("refusal = %v, want no steps", err)
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Errorf("refusal = %v, want %q", err, test.want)
			}
		})
	}
}

// An older build could leave a temporary file beside a skill (T-510).
func TestUnexpectedSkillErrorExplainsOnlyALeftoverFile(t *testing.T) {
	t.Parallel()
	for name, explained := range map[string]bool{".taskrail-durable-0123456789abcdef0123456789abcdef": true, "notes.md": false} {
		err := unexpectedSkillError(".agents/skills/a/" + name)
		if !strings.Contains(err.Error(), name+" contains adopter-owned content") || strings.Contains(err.Error(), "outside this worktree") != explained {
			t.Errorf("refusal = %v", err)
		}
	}
}

// Without a command to show, a plan that was set aside must still not be replaced by a new,
// empty one (T-536).
func TestInitLocalRefusesBesideASavedPlanInAnUnprintablePath(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "a`b")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	seeded := seedReplacedMarker(t)
	if err := os.CopyFS(root, os.DirFS(seeded)); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, ".taskrail", "local"), filepath.Join(root, ".git", savedLocalPlanName)); err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "rm", "--quiet", "--force", ".taskrail/config.yml")
	svc := newTestService(t, root, time.Now())
	_, err := svc.Init(InitInput{Local: true})
	if err == nil || !strings.Contains(err.Error(), "docs/commands.md") || strings.Contains(err.Error(), "mv ") {
		t.Errorf("init --local = %v, want a refusal without a command", err)
	}
	if docs := readFileString(t, filepath.Join("..", "..", "docs", "commands.md")); !strings.Contains(docs, "### A local plan and a committed plan on different branches") {
		t.Error("docs/commands.md lacks the section that the message names")
	}

	writeFile(t, filepath.Join(root, ".git", "taskrail", "mutation.lock"), "{")
	if err := svc.RequireInitialized(); err == nil || !strings.Contains(err.Error(), "taskrail lock status") {
		t.Errorf("with a held lock = %v, want lock status", err)
	}
}

// Recovery comes first, but not beside the committed plan: files that Git wrote can match
// the transaction there (T-536).
func TestRecoveryAfterAReplacedMarkerWaitsForTheOldBranch(t *testing.T) {
	t.Parallel()
	root := seedReplacedMarker(t)
	requireRecoveryDirectoryDurability(t, root)
	repository := repolock.Repository{Root: root, GitCommonDir: filepath.Join(root, ".git"), Mode: repolock.ModeLocal}
	fabricateRetained(t, repository, recoverFixtureID, "review publish", "publishing", []recoverMember{
		{kind: durabletx.Managed, reported: "planning/reviews/a.md", path: "planning/reviews/a.md",
			candidate: []byte("new"), present: true, onDisk: []byte("new")},
		{kind: durabletx.Managed, reported: "planning/reviews/b.md", path: "planning/reviews/b.md", candidate: []byte("new")},
	}, "")
	recovery := func() (*Service, error) {
		t.Helper()
		svc, err := NewRecoveryService(root)
		if err != nil {
			t.Fatal(err)
		}
		_, err = svc.RecoverTransaction(context.Background(), recoverFixtureID, true)
		return svc, err
	}

	before := snapshotTree(t, root)
	svc, err := recovery()
	if err == nil || !strings.Contains(err.Error(), "check out the branch") {
		t.Errorf("recover beside the committed plan = %v", err)
	}
	step, err := svc.LockNextStep(context.Background(), LockStatusResult{})
	if err != nil || !strings.Contains(step, "check out the branch") {
		t.Errorf("lock status = %q, %v", step, err)
	}
	if !maps.Equal(snapshotTree(t, root), before) {
		t.Error("the refused recovery changed files")
	}

	runGit(t, root, "rm", "--quiet", "--force", ".taskrail/config.yml")
	if _, err := recovery(); err != nil {
		t.Fatalf("recover on the old branch: %v", err)
	}
	if exists(filepath.Join(root, ".taskrail", "local", "planning", "reviews", "a.md")) {
		t.Error("recovery left the half-published file in the local plan")
	}
	if _, err := NewService(root); err == nil || !strings.Contains(err.Error(), "'storage_mode: local'") {
		t.Errorf("after recovery = %v, want the steps", err)
	}
}
