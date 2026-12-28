package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// failLocalStart makes `init --local` fail after its transaction began, because
// .gitignore shows the plan again. With keep, the rollback cannot clear the
// transaction, because a file is in the way of the directory for finished ones.
func failLocalStart(t *testing.T, keep bool) (root string, repair func()) {
	t.Helper()
	root = setupUninitializedGitRepo(t)
	requireRecoveryDirectoryDurability(t, root)
	ignore, blocker := filepath.Join(root, ".gitignore"), filepath.Join(root, ".git", "taskrail", "completed-transactions")
	writeFileCLI(t, ignore, "!/.taskrail/config.yml\n")
	if keep {
		if err := os.MkdirAll(filepath.Dir(blocker), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFileCLI(t, blocker, "")
	}
	out, err := runRoot(t, "init", "--local")
	if err == nil {
		t.Fatalf("init --local succeeded: %s", out)
	}
	if _, statErr := os.Stat(filepath.Join(root, ".git", "taskrail", "transactions")); (statErr == nil) != keep {
		t.Fatalf("a retained transaction = %v, want %v: %v", statErr == nil, keep, err)
	}
	return root, func() {
		for _, name := range []string{ignore, blocker} {
			if err := os.RemoveAll(name); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func mustRun(t *testing.T, args ...string) string {
	t.Helper()
	out, err := runRoot(t, args...)
	if err != nil {
		t.Fatalf("%v: %v (%s)", args, err, out)
	}
	return out
}

func TestFailedLocalStartRecoversAsPrinted(t *testing.T) {
	_, repair := failLocalStart(t, true)
	repair()
	printed := printedLockCommand.FindAllString(mustRun(t, "lock", "status"), -1)
	if len(printed) != 1 {
		t.Fatalf("lock status printed %q, want one command", printed)
	}
	mustRun(t, append(strings.Fields(printed[0])[1:], "--apply")...)
	mustRun(t, "init", "--local")
	mustRun(t, "validate")
}

// Builds before T-585 removed the directories that recovery needs.
func TestLocalStartWithoutItsDirectoriesNamesAStepThatWorks(t *testing.T) {
	root, repair := failLocalStart(t, true)
	repair()
	setAside := regexp.MustCompile(`entries of (.+) whose names start with ([0-9a-f]{32}) to another place`)
	other := filepath.Join(t.TempDir(), "other")
	runLoopGit(t, root, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "--quiet", "--allow-empty", "-m", "a")
	runLoopGit(t, root, "worktree", "add", "--quiet", other)
	t.Chdir(other)
	if text := mustRun(t, "lock", "status"); setAside.MatchString(text) {
		t.Fatalf("another worktree sets a transaction aside that can still recover: %s", text)
	}
	t.Chdir(root)
	if err := os.RemoveAll(filepath.Join(root, ".taskrail")); err != nil {
		t.Fatal(err)
	}
	step := setAside.FindStringSubmatch(mustRun(t, "lock", "status"))
	if step == nil {
		t.Fatalf("lock status names no step: %s", mustRun(t, "lock", "status"))
	}
	entries, err := filepath.Glob(filepath.Join(step[1], step[2]+"*"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("entries of %s = %v, %v", step[2], entries, err)
	}
	for _, entry := range entries {
		if err := os.Rename(entry, filepath.Join(t.TempDir(), filepath.Base(entry))); err != nil {
			t.Fatal(err)
		}
	}
	mustRun(t, "init", "--local")
	mustRun(t, "validate")
}

func TestRolledBackLocalStartRemovesOnlyItsOwnDirectories(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a read-only directory does not stop this user")
	}
	root := setupUninitializedGitRepo(t)
	readOnly := filepath.Join(root, ".claude", "skills")
	for _, dir := range []string{filepath.Join(root, ".agents"), filepath.Join(root, ".taskrail", "local", "planning"), readOnly} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(readOnly, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(readOnly, 0o755) })
	before := worktreeDirectories(t, root)
	if out, err := runRoot(t, "init", "--local", "--with-skills"); err == nil {
		t.Fatalf("init --local succeeded: %s", out)
	}
	if after := worktreeDirectories(t, root); after != before {
		t.Fatalf("directories after the failure:\n%s\nwant:\n%s", after, before)
	}
}

func worktreeDirectories(t *testing.T, root string) string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(root, func(name string, entry os.DirEntry, err error) error {
		if err == nil && entry.Name() == ".git" {
			return filepath.SkipDir
		}
		found = append(found, name)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(found, "\n")
}
