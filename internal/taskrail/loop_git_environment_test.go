package taskrail

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// T-572: each limit, on both sides, and the texts that vendors and wrappers print.
func TestLoopRefusesGitOlderThanItsModeNeeds(t *testing.T) {
	sequential := LoopInvocation{Parallel: 1, MaxIterations: 5}
	checked := LoopInvocation{Parallel: 1, MaxIterations: 5, Check: "check"}
	parallel := LoopInvocation{Parallel: 2, MaxIterations: 2, Check: "check"}
	review := LoopInvocation{Parallel: 2, MaxIterations: 2, Check: "check", Delivery: "review"}
	narrow := LoopInvocation{Parallel: 4, MaxIterations: 1}
	for _, test := range []struct {
		version    string
		invocation LoopInvocation
		refused    string // the versions that the message names, if it refuses
	}{
		{"git version 2.28.1\n", parallel, "2.29 or later, but the git in PATH is version 2.28.1"},
		{"git version 2.29.0\n", parallel, ""},
		{"git version 2.28.1\n", review, "2.29 or later, but the git in PATH is version 2.28.1"},
		{"git version 2.29.0\n", review, ""},
		{"git version 2.14.6\n", checked, "2.15 or later, but the git in PATH is version 2.14.6"},
		{"git version 2.15.0\n", checked, ""},
		{"git version 2.10.5\n", sequential, "2.11 or later, but the git in PATH is version 2.10.5"},
		{"git version 2.11.0\n", sequential, ""},
		{"git version 2.11.0\n", narrow, ""},
		{"git version 1.30.0\n", sequential, "2.11 or later, but the git in PATH is version 1.30.0"},
		{"git version 3.0.0\n", parallel, ""},
		{"git version 2.39.5 (Apple Git-154)\n", parallel, ""},
		{"git version 2.24.3 (Apple Git-128)\n", parallel, "version 2.24.3 (Apple Git-128)"},
		{"git version 2.47.1.windows.1\r\n", parallel, ""},
		{"git version 2.28.0.windows.1\r\n", parallel, "version 2.28.0.windows.1"},
		{"notice\ngit version 2.28.1\nhub version 2.14.2\n", parallel, "version 2.28.1"},
		{"git version unknown\n", parallel, ""},
		{"git version 2.99999999999999999999\n", parallel, ""},
		{"", parallel, ""},
	} {
		err := refuseOldLoopGit(test.version, test.invocation)
		if test.refused == "" {
			if err != nil {
				t.Errorf("%q refused: %v", test.version, err)
			}
			continue
		}
		if err == nil || MachineFailureFor(err).Code != MachineCodeUnsupported || !strings.HasSuffix(err.Error(), test.refused) {
			t.Errorf("%q: want unsupported ending in %q, got %v", test.version, test.refused, err)
		}
	}
}

// Each variable alone moves part of Git's state to a clone at the same commit,
// which every other preflight check accepts (T-478).
func TestSequentialLoopRefusesVariablesNamingAnotherRepository(t *testing.T) {
	clearLoopChildEnvironment(t)
	t.Setenv("GO_WANT_LOOP_CHILD", "1")
	repo, svc := loopFixture(t)
	writeTask(t, repo, "T-001-ready", "Ready", "todo", "high", "specs/v0.1.0.md#summary", nil)
	if _, err := svc.MutateTaskLoopPolicy(LoopPolicyMutationInput{TaskID: "T-001-ready", Operation: LoopPolicyAllow, Reason: "ready"}); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "allow task")
	other := filepath.Join(t.TempDir(), "other")
	runGit(t, repo, "clone", "--quiet", repo, other)
	otherGit := filepath.Join(other, ".git")
	index, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	// What git commit <path> exports to its pre-commit hook.
	temporaryIndex := filepath.Join(repo, ".git", "next-index-1.lock")
	writeFile(t, temporaryIndex, string(index))

	repositories := []*Service{svc, newTestService(t, other, time.Now())}
	snapshot := func() (snapshots [2]loopCheckSnapshot) {
		for i, repository := range repositories {
			var err error
			if snapshots[i], err = repository.loopCheckSnapshot(); err != nil {
				t.Fatal(err)
			}
		}
		return snapshots
	}
	for name, variables := range map[string]map[string]string{
		"repository":       {"GIT_DIR": otherGit, "GIT_WORK_TREE": other},
		"git directory":    {"GIT_DIR": otherGit},
		"worktree":         {"GIT_WORK_TREE": other},
		"common directory": {"GIT_COMMON_DIR": otherGit},
		"index":            {"GIT_INDEX_FILE": filepath.Join(otherGit, "index")},
		"temporary index":  {"GIT_INDEX_FILE": temporaryIndex},
		"objects":          {"GIT_OBJECT_DIRECTORY": filepath.Join(otherGit, "objects")},
		"ref store":        {"GIT_REFERENCE_BACKEND": "files://" + otherGit},
		"ref format":       {"GIT_REFERENCE_BACKEND": "reftable"},
		"nothing":          {"GIT_DIR": filepath.Join(other, "missing")},
	} {
		t.Run(name, func(t *testing.T) {
			before := snapshot()
			record := filepath.Join(t.TempDir(), "child")
			t.Run("loop", func(t *testing.T) {
				for name, value := range variables {
					t.Setenv(name, value)
				}
				_, dryErr := svc.LoopDryRun(LoopInvocation{DryRun: true, MaxIterations: 1, Parallel: 3})
				_, err := svc.LoopExecute(context.Background(), LoopInvocation{MaxIterations: 1, Child: []string{os.Args[0], "-test.run=^TestLoopLaunchChildHelper$", "--", "observe", record}})
				if err == nil || dryErr == nil || err.Error() != dryErr.Error() || MachineFailureFor(err).Code != MachineCodeGitState || MachineFailureFor(dryErr).Code != MachineCodeGitState {
					t.Fatalf("refusals differ or are missing: loop %v, dry run %v", err, dryErr)
				}
				for name := range variables {
					if !strings.Contains(err.Error(), name) {
						t.Errorf("refusal does not name %s: %v", name, err)
					}
				}
			})
			if fileExists(record + ".launches") {
				t.Error("child started")
			}
			if !reflect.DeepEqual(before, snapshot()) {
				t.Error("a repository changed")
			}
		})
	}
}

// With a path for the ref store, Git picks a linked worktree's HEAD by the last
// name in GIT_DIR, so a link to the right directory can select another worktree.
// That name starts after the last "/", so GIT_DIR needs forward slashes even on
// Windows.
func TestSequentialLoopRefusesGitDirSelectingAnotherWorktree(t *testing.T) {
	repo, _ := loopFixture(t)
	linked := filepath.Join(t.TempDir(), "linked")
	runGit(t, repo, "worktree", "add", "--quiet", linked)
	runGit(t, repo, "worktree", "add", "--quiet", filepath.Join(t.TempDir(), "other"))
	commonGit := filepath.Join(repo, ".git")
	linkedGit := filepath.Join(commonGit, "worktrees", "linked")
	// Windows drops ".." before it follows a link, so the default ../.. would
	// start at the alias.
	writeFile(t, filepath.Join(linkedGit, "commondir"), commonGit+"\n")
	alias := filepath.Join(t.TempDir(), "other")
	if err := os.Symlink(linkedGit, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	svc := newTestService(t, linked, time.Now())
	t.Setenv("GIT_DIR", filepath.ToSlash(alias))
	if _, err := svc.LoopDryRun(LoopInvocation{DryRun: true, MaxIterations: 1}); err != nil {
		t.Fatalf("a link alone names the source: %v", err)
	}
	t.Setenv("GIT_REFERENCE_BACKEND", "files://"+commonGit)
	_, err := svc.LoopDryRun(LoopInvocation{DryRun: true, MaxIterations: 1})
	if MachineFailureFor(err).Code != MachineCodeGitState || !strings.HasSuffix(err.Error(), ": GIT_DIR") {
		t.Fatalf("want a refusal naming GIT_DIR, got %v", err)
	}
	t.Setenv("GIT_DIR", filepath.ToSlash(linkedGit))
	if _, err := svc.LoopDryRun(LoopInvocation{DryRun: true, MaxIterations: 1}); err != nil {
		t.Fatalf("the directory's own name selects the source: %v", err)
	}
}

// Git exports such variables to the hooks of the source itself (T-478).
func TestSequentialLoopKeepsVariablesNamingTheSource(t *testing.T) {
	repo, _ := loopFixture(t)
	linked := filepath.Join(t.TempDir(), "linked")
	runGit(t, repo, "worktree", "add", "--quiet", linked)
	alias := filepath.Join(t.TempDir(), "alias")
	aliasErr := os.Symlink(repo, alias)
	borrowed := filepath.Join(t.TempDir(), "borrowed")
	runGit(t, repo, "clone", "--quiet", "--shared", repo, borrowed)
	if err := os.Remove(filepath.Join(borrowed, ".git", "objects", "info", "alternates")); err != nil {
		t.Fatal(err)
	}
	naming := func(gitDir, commonDir, worktree string) map[string]string {
		return map[string]string{
			"GIT_DIR": gitDir, "GIT_COMMON_DIR": commonDir, "GIT_WORK_TREE": worktree,
			"GIT_INDEX_FILE": filepath.Join(gitDir, "index"), "GIT_OBJECT_DIRECTORY": filepath.Join(commonDir, "objects"),
		}
	}
	linkedGit := filepath.Join(repo, ".git", "worktrees", "linked")
	for name, test := range map[string]struct {
		root      string
		variables map[string]string
	}{
		"relative":         {repo, naming(".git", ".git", ".")},
		"symlinked":        {repo, naming(filepath.Join(alias, ".git"), filepath.Join(alias, ".git"), alias)},
		"linked worktree":  {linked, naming(linkedGit, filepath.Join(repo, ".git"), linked)},
		"linked ref store": {linked, map[string]string{"GIT_REFERENCE_BACKEND": "files://" + filepath.Join(repo, ".git")}},
		"namespace":        {repo, map[string]string{"GIT_NAMESPACE": "caller"}},
		"needed objects":   {borrowed, map[string]string{"GIT_ALTERNATE_OBJECT_DIRECTORIES": filepath.Join(repo, ".git", "objects")}},
	} {
		t.Run(name, func(t *testing.T) {
			if name == "symlinked" && aliasErr != nil {
				t.Skipf("symlinks unavailable: %v", aliasErr)
			}
			svc := newTestService(t, test.root, time.Now())
			for name, value := range test.variables {
				t.Setenv(name, value)
			}
			if _, err := svc.LoopDryRun(LoopInvocation{DryRun: true, MaxIterations: 1}); err != nil {
				t.Fatal(err)
			}
			if _, err := localExcludePath(svc.paths); err != nil {
				t.Fatal(err)
			}
			for name, value := range test.variables {
				if got := os.Getenv(name); got != value {
					t.Errorf("loop changed %s to %q", name, got)
				}
			}
		})
	}
}
