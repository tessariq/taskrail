//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package taskrail

import (
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// resolveConflict stands in for a conflict child: it takes the candidate's side,
// leaves unstaged output, and then runs the leftover commands. The aggregate
// child requires the last accepted file and leaves attributes.
const resolveConflict = `set -e
if grep -q aggregate_gate; then test -e independent.txt; mkdir -p .git/info; : >.git/info/attributes; exit 0; fi
git checkout --quiet --theirs -- shared.txt
git add shared.txt
echo unstaged >collateral.txt
`

const changingHook = `mkdir -p .git/hooks
printf '#!/bin/sh\necho hooked >hooked.txt; git add hooked.txt\n' >.git/hooks/pre-commit
chmod +x .git/hooks/pre-commit
`

// T-462: a conflict child or check shares .git with every later candidate, and
// neither Git status nor a reset reveals most of what it can leave there.
func TestParallelIntegrationIgnoresLeftoverGitState(t *testing.T) {
	for name, tc := range map[string]struct {
		child, check string
		failed       bool
	}{
		// Rollback then resets to the replaced tree, which Git reports as clean.
		"replace ref of a failed child": {child: "git replace -f HEAD HEAD^; exit 1", failed: true},
		"attributes":                    {child: "mkdir -p .git/info; echo '* merge=union' >.git/info/attributes"},
		"commit hook":                   {child: changingHook},
		"changed FETCH_HEAD":            {child: "git fetch --quiet . HEAD"},
		// It cannot be deleted, like a Go module cache.
		"read-only directory":       {child: "mkdir out; : >out/file; chmod 555 out"},
		"attributes from the check": {check: "test ! -e .git/info/attributes; mkdir -p .git/info; echo '* merge=union' >.git/info/attributes"},
		"hook from the check":       {check: changingHook},
	} {
		t.Run(name, func(t *testing.T) {
			invocation := LoopInvocation{MaxIterations: 1, Child: []string{"/bin/sh", "-c", resolveConflict + tc.child}}
			if tc.check != "" {
				invocation.Check = writeLoopScript(t, filepath.Join(t.TempDir(), "check"), "set -e\n"+tc.check)
			}
			fixtures := []parallelFixture{
				{"T-001-ready", map[string]string{"first.txt": "T-001\n", "shared.txt": "T-001\n"}},
				{"T-002-ready", map[string]string{"shared.txt": "T-002\n"}},
				{"T-003-ready", map[string]string{"independent.txt": "T-003\n"}},
				{"T-004-ready", map[string]string{"shared.txt": "T-004\n"}},
			}
			// A hooks path of the host's own would keep the leftover hooks from running.
			config := filepath.Join(t.TempDir(), "gitconfig")
			writeFile(t, config, "[user]\n\tname = Test\n\temail = test@example.com\n")
			t.Setenv("GIT_CONFIG_GLOBAL", config)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			batch, violations := integrateParallelFixtures(t, context.Background(), invocation, fixtures)
			t.Cleanup(func() { _ = exec.Command("chmod", "-R", "u+w", filepath.Dir(*batch.Integration.Workspace)).Run() })

			accepted := []string{"T-001-ready", "T-002-ready", "T-003-ready", "T-004-ready"}
			if tc.failed {
				accepted = []string{"T-001-ready", "T-003-ready"}
			}
			if len(violations) != 0 || !batch.Integration.AggregatePass || !slices.Equal(batch.Integration.AcceptedTasks, accepted) {
				t.Fatalf("integration = %+v, workers = %+v, violations = %+v", batch.Integration, batch.Workers, violations)
			}
			if children := batch.Integration.Children; len(children) != 3 || children[1].Role != "conflict_resolution" {
				t.Errorf("children = %+v, want T-004 to conflict like T-002", children)
			}
			root, parent, want := *batch.Integration.Workspace, batch.Integration.BaseHead, map[string]string{}
			if tc.check != "" && fileExists(filepath.Join(root, ".git", "info", "attributes")) {
				t.Error("publication would read a clone that the final check changed")
			}
			t.Setenv("GIT_NO_REPLACE_OBJECTS", "1")
			for i, worker := range batch.Workers {
				if !slices.Contains(accepted, worker.Task.TaskID) {
					continue
				}
				maps.Copy(want, fixtures[i].files)
				requireParallelCommit(t, root, parent, worker, batch.Integration.BaseHead, want)
				parent = *worker.IntegratedCommit
			}
		})
	}
}

// requireParallelCommit compares everything an integration commit carries with
// its frozen candidate and the files expected since base.
func requireParallelCommit(t *testing.T, root, parent string, worker ParallelWorker, base string, want map[string]string) {
	t.Helper()
	commit, got := *worker.IntegratedCommit, map[string]string{}
	for _, file := range strings.Fields(gitOutput(t, root, "diff", "--name-only", base, commit)) {
		if file != "planning/STATE.md" {
			got[file] = gitOutput(t, root, "show", commit+":"+file) + "\n"
		}
	}
	if !maps.Equal(got, want) {
		t.Errorf("%s committed %q, want %q", worker.Task.TaskID, got, want)
	}
	const metadata = "--format=%an|%ae|%aI|%cn|%ce|%cI|%B"
	candidate := gitOutput(t, *worker.Workspace, "show", "-s", metadata, *worker.CandidateCommit)
	if got := gitOutput(t, root, "show", "-s", metadata, commit); got != candidate {
		t.Errorf("%s metadata = %q, want %q", worker.Task.TaskID, got, candidate)
	}
	if got := gitOutput(t, root, "show", "-s", "--format=%P", commit); got != parent {
		t.Errorf("%s parents = %q, want %q", worker.Task.TaskID, got, parent)
	}
}

// The caller's own Git configuration still applies, so its hooks run. One that
// changes the commit must not get past validation.
func TestParallelIntegrationRejectsCommitChangedByCallerHook(t *testing.T) {
	for name, tc := range map[string]struct{ hook, script, reason string }{
		"tree":    {"pre-commit", "echo hooked >hooked.txt; git add hooked.txt", "differs from its validated tree"},
		"author":  {"post-commit", "[ -e .git/amended ] || { : >.git/amended; git commit --quiet --amend --no-edit --author='Other <other@example.com>'; }", "differs from its frozen candidate"},
		"parent":  {"post-commit", "[ -e .git/extra ] || { : >.git/extra; git commit --quiet --allow-empty -C HEAD; }", "does not directly follow"},
		"message": {"commit-msg", `echo hooked >>"$1"`, "differs from its frozen candidate"},
	} {
		t.Run(name, func(t *testing.T) {
			hooks := t.TempDir()
			script := `case $(git rev-parse --show-toplevel) in */integration) ` + tc.script + `;; esac`
			writeLoopScript(t, filepath.Join(hooks, tc.hook), script)
			config := filepath.Join(t.TempDir(), "gitconfig")
			writeFile(t, config, "[core]\n\thooksPath = "+hooks+"\n[user]\n\tname = Test\n\temail = test@example.com\n")
			t.Setenv("GIT_CONFIG_GLOBAL", config)
			batch, violations := integrateParallelFixtures(t, context.Background(), LoopInvocation{MaxIterations: 1, Child: []string{"/bin/sh", "-c", "cat >/dev/null"}},
				[]parallelFixture{{"T-001-ready", map[string]string{"first.txt": "T-001\n"}}})
			worker := batch.Workers[0]
			if len(violations) != 0 || worker.Outcome != "integration_failed" || len(worker.Violations) != 1 ||
				worker.Violations[0].Code != "integration_failed" || !strings.Contains(worker.Violations[0].Message, tc.reason) {
				t.Fatalf("worker = %+v, violations = %+v, want integration_failed with %q", worker, violations, tc.reason)
			}
		})
	}
}

// Internal clones are no retained workspaces, so one that cannot be deleted is
// reported even when another workspace keeps the batch directory.
func TestParallelCleanupReportsUndeletableScratch(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can delete from a read-only directory")
	}
	owner, err := loopParallelWorkspaceOwner(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	integration, base, old := filepath.Join(owner.path, "integration"), filepath.Join(owner.path, "base"), filepath.Join(owner.path, "o0")
	for _, dir := range []string{integration, base, old} {
		writeFile(t, filepath.Join(dir, "file"), "content\n")
	}
	if err := os.Chmod(old, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(old, 0o700) })
	batch := ParallelBatch{Integration: ParallelIntegration{Workspace: &integration, scratch: []string{base, old, filepath.Join(owner.path, "missing")}}}
	violations := (&Service{}).cleanupParallelWorkspaces(owner, "always", &batch)
	if len(violations) != 1 || violations[0].Code != "cleanup_failed" {
		t.Fatalf("violations = %+v, want one for the undeletable clone", violations)
	}
	if dirExists(base) || !fileExists(filepath.Join(integration, "file")) {
		t.Fatal("cleanup must delete internal clones and keep the retained workspace")
	}
}
