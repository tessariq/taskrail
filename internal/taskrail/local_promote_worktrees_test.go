package taskrail

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// All worktrees share the exclusions that a promotion removes, so it must not show Git
// what they hide elsewhere. Other worktrees do not stop it (T-559).
func TestLocalPromoteBesideOtherWorktrees(t *testing.T) {
	t.Parallel()

	const skill = ".claude/skills/autonomous-task"
	file := func(name, content string) func(*testing.T, string) {
		return func(t *testing.T, other string) {
			t.Helper()
			writeFile(t, filepath.Join(other, filepath.FromSlash(name)), content)
		}
	}
	marker := func(mode string) func(*testing.T, string) {
		return file(markerRelPath(), layout2Marker(mode, "specs", "planning"))
	}
	for _, test := range []struct {
		name       string
		fromLinked bool
		prepare    func(t *testing.T, other string)
		withSkills bool
		separate   bool   // main has a separate Git directory
		refusal    string // empty when the plan is promoted
	}{
		{name: "main without a plan", fromLinked: true, prepare: func(*testing.T, string) {}},
		{name: "remains of a promotion and an uncommitted committed plan", prepare: func(t *testing.T, other string) {
			t.Helper()
			marker("committed")(t, other)
			file(".taskrail/local/planning/artifacts/report.json", "{}\n")(t, other)
			file(".taskrail/local/runtime/origin.json", "{}\n")(t, other)
		}},
		{name: "skill elsewhere while skills stay excluded", prepare: file(skill+"/SKILL.md", "mine\n")},
		{name: "skill elsewhere", prepare: file(skill+"/SKILL.md", "mine\n"), withSkills: true, refusal: "--with-skills"},
		{name: "local plan in main", fromLinked: true, prepare: func(t *testing.T, other string) {
			t.Helper()
			if _, err := newTestService(t, other, time.Now()).Init(InitInput{Local: true}); err != nil {
				t.Fatal(err)
			}
		}, refusal: "taskrail-local-plan' && rm '"},
		{name: "local plan without a marker", prepare: file(".taskrail/local/planning/STATE.md", "state\n"), refusal: "STATE.md"},
		{name: "damaged marker", prepare: file(markerRelPath(), ""), refusal: "config.yml"},
		{name: "deleted", prepare: func(t *testing.T, other string) {
			t.Helper()
			if err := os.RemoveAll(other); err != nil {
				t.Fatal(err)
			}
		}, refusal: "git worktree prune"},
		{name: "another repository in its place", prepare: func(t *testing.T, other string) {
			t.Helper()
			if err := os.RemoveAll(other); err != nil {
				t.Fatal(err)
			}
			initLocalGitRepo(t, other)
		}, refusal: "another repository"},
		{name: "record of a moved one leads to another", prepare: func(t *testing.T, other string) {
			t.Helper()
			moved := filepath.Join(t.TempDir(), "moved")
			runLocalGit(t, other, "worktree", "add", "--quiet", "--detach", moved)
			marker("local")(t, moved)
			writeFile(t, filepath.Join(gitOutput(t, moved, "rev-parse", "--absolute-git-dir"), "gitdir"), filepath.ToSlash(filepath.Join(other, ".git"))+"\n")
		}, refusal: "git worktree repair"},
		{name: "main marked as bare", fromLinked: true, prepare: func(t *testing.T, other string) {
			t.Helper()
			marker("local")(t, other)
			runLocalGit(t, other, "config", "core.bare", "true")
		}, refusal: "core.bare"},
		{name: "separate main marked as bare", fromLinked: true, separate: true, prepare: func(t *testing.T, other string) {
			t.Helper()
			marker("local")(t, other)
			config := filepath.Join(gitOutput(t, other, "rev-parse", "--absolute-git-dir"), "config")
			runLocalGit(t, other, "config", "--file", config, "core.worktree", other)
			runLocalGit(t, other, "config", "--file", config, "core.bare", "true")
		}, refusal: "core.bare"},
		{name: "core.worktree names a linked one", fromLinked: true, prepare: func(t *testing.T, other string) {
			t.Helper()
			marker("local")(t, other)
			extra := filepath.Join(t.TempDir(), "extra")
			runLocalGit(t, other, "worktree", "add", "--quiet", "--detach", extra)
			runLocalGit(t, other, "config", "core.worktree", extra)
		}, refusal: "core.worktree"},
		{name: "not listed by Git", prepare: func(t *testing.T, other string) {
			t.Helper()
			writeFile(t, filepath.Join(gitOutput(t, other, "rev-parse", "--absolute-git-dir"), "gitdir"), "")
		}, refusal: "git worktree repair"},
		{name: "unreadable plan", prepare: func(t *testing.T, other string) {
			t.Helper()
			if runtime.GOOS == "windows" || os.Geteuid() == 0 {
				t.Skip("needs a directory that this user cannot read")
			}
			file(".taskrail/local/planning/STATE.md", "state\n")(t, other)
			local := filepath.Join(other, ".taskrail", "local")
			if err := os.Chmod(local, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(local, 0o755) })
		}, refusal: "could not open directory"},
		{name: "main that Git does not locate", fromLinked: true, separate: true, prepare: func(*testing.T, string) {}, refusal: "core.worktree"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			main, linked := t.TempDir(), filepath.Join(t.TempDir(), "linked")
			initLocalGitRepo(t, main)
			requireRecoveryDirectoryDurability(t, main)
			runLocalGit(t, main, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "--allow-empty", "-qm", "initial")
			runLocalGit(t, main, "worktree", "add", "--quiet", "--detach", linked)
			if test.separate {
				runLocalGit(t, main, "init", "--quiet", "--separate-git-dir", filepath.Join(t.TempDir(), "separate"))
			}
			repo, other := main, linked
			if test.fromLinked {
				repo, other = linked, main
			}
			if _, err := newTestService(t, repo, time.Now()).Init(InitInput{Local: true}); err != nil {
				t.Fatal(err)
			}
			exclude := filepath.FromSlash(gitOutput(t, repo, "rev-parse", "--path-format=absolute", "--git-path", "info/exclude"))
			writeFile(t, exclude, strings.Replace(readFileString(t, exclude), localExcludeEnd, skill+"\n"+localExcludeEnd, 1))
			test.prepare(t, other)
			before := readFileString(t, exclude)

			svc, err := NewService(repo)
			if err != nil {
				t.Fatal(err)
			}
			status, err := svc.LocalStatus()
			if err != nil {
				t.Fatal(err)
			}
			_, previewErr := svc.LocalPromote(LocalPromoteInput{WithSkills: test.withSkills})
			if !test.withSkills && status.PromotionReady != (previewErr == nil) {
				t.Errorf("status = %+v, but preview = %v", status, previewErr)
			}
			_, err = svc.LocalPromote(LocalPromoteInput{Apply: true, WithSkills: test.withSkills})
			if test.refusal == "" {
				if previewErr != nil || err != nil {
					t.Fatalf("promotion = %v, %v", previewErr, err)
				}
				if got := gitOutput(t, repo, "status", "--porcelain", "--untracked-files=all"); !strings.Contains(got, markerRelPath()) || strings.Contains(got, localStorageRoot) {
					t.Errorf("status of the promoted plan = %q", got)
				}
				if got := gitOutput(t, other, "status", "--porcelain", "--untracked-files=all"); strings.Contains(got, localStorageRoot) || strings.Contains(got, skill) {
					t.Errorf("promotion exposed %q", got)
				}
				return
			}
			for _, err := range []error{previewErr, err} {
				if err == nil || !strings.Contains(err.Error(), test.refusal) {
					t.Errorf("promotion = %v, want a refusal with %q", err, test.refusal)
				}
			}
			if !test.withSkills && (len(status.Violations) != 1 || status.Violations[0].Message != previewErr.Error()) {
				t.Errorf("violations = %+v, want %v", status.Violations, previewErr)
			}
			if got := readFileString(t, exclude); got != before {
				t.Errorf("refused promotion changed the exclusion:\n%s", got)
			}
			if _, err := os.Stat(filepath.Join(repo, "planning")); !os.IsNotExist(err) {
				t.Errorf("refused promotion wrote planning: %v", err)
			}
		})
	}
}
