package durablefs_test

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tessariq/taskrail/internal/durablefs"
	"github.com/tessariq/taskrail/internal/durabletx"
	"github.com/tessariq/taskrail/internal/repolock"
)

const (
	killRootEnv = "DURABLEFS_KILL_ROOT"
	killModeEnv = "DURABLEFS_KILL_MODE"
	killStepEnv = "DURABLEFS_KILL_STEP"
	killedCode  = 3
	killTxID    = "0123456789abcdef0123456789abcdef"
)

// TestKillHelperProcess publishes or recovers one transaction and exits without
// any cleanup at the requested step, as a killed process does.
func TestKillHelperProcess(t *testing.T) {
	root := os.Getenv(killRootEnv)
	if root == "" {
		t.Skip("helper process entry point; runs only when re-executed")
	}
	steps, err := strconv.Atoi(os.Getenv(killStepEnv))
	if err != nil {
		t.Fatal(err)
	}
	durablefs.OnStagedFile(func() {
		if steps--; steps == 0 {
			os.Exit(killedCode)
		}
	})
	if err := publishOrRecover(root, os.Getenv(killModeEnv)); err != nil {
		t.Fatal(err)
	}
}

func publishOrRecover(root, mode string) error {
	repo := repolock.Repository{Root: root, Mode: repolock.ModeCommitted}
	lock, err := repolock.Acquire(context.Background(), repolock.Request{Repository: repo, Command: "init",
		TransactionID: killTxID, Capability: repolock.Capability{Commands: []string{"init"}}})
	if err != nil {
		return err
	}
	defer func() { _ = lock.Release() }()
	if mode == "recover" {
		_, err = durabletx.Recover(context.Background(), lock, repo, durabletx.RecoveryRequest{TransactionID: killTxID, Apply: true,
			OwnerCommand: "init", Validate: func(string, []durabletx.Evidence) error { return nil }})
		return err
	}
	member := func(path, content string) durabletx.Member {
		return durabletx.Member{Kind: durabletx.Managed, Reported: path, Path: path, Content: []byte(content)}
	}
	marker, old := member("config.yml", "new marker"), member("plan/old.md", "")
	marker.Fence = []byte("fence")
	old.Delete, old.Content = true, nil
	_, err = durabletx.Run(context.Background(), lock, repo, durabletx.Request{Command: "init",
		Members: []durabletx.Member{marker, old, member("plan/new.md", "new"), member("plan/state.md", "new state")}})
	return err
}

func runKilled(t *testing.T, root, mode string, step int) (killed bool) {
	t.Helper()
	command := exec.Command(os.Args[0], "-test.run=^TestKillHelperProcess$")
	command.Env = append(os.Environ(), killRootEnv+"="+root, killModeEnv+"="+mode, killStepEnv+"="+strconv.Itoa(step))
	output, err := command.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == killedCode {
		if err := os.Remove(repolock.LockPath(repolock.Repository{Root: root, Mode: repolock.ModeCommitted})); err != nil {
			t.Fatal(err)
		}
		return true
	}
	if err != nil {
		t.Fatalf("%s to step %d: %v\n%s", mode, step, err, output)
	}
	return false
}

func newKillRoot(t *testing.T, files map[string]string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "plan"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func readPlan(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(name)
		relative, _ := filepath.Rel(root, name)
		// Documents of a finished transaction stay behind by design.
		if !strings.Contains(relative, "completed-transactions") || strings.HasPrefix(entry.Name(), ".taskrail-durable-") {
			files[filepath.ToSlash(relative)] = string(data)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// A kill while a transaction has a temporary file, followed by one during recovery,
// must leave a state that recovery finishes without a temporary file (T-513).
func TestRecoveryFinishesAfterAKillWithAStagedFile(t *testing.T) {
	durablefs.RequireDirectoryPublication(t)
	original := map[string]string{"config.yml": "old marker", "plan/old.md": "old", "plan/state.md": "old state"}
	candidate := map[string]string{"config.yml": "new marker", "plan/new.md": "new", "plan/state.md": "new state"}
	outcomes := map[string]bool{}
	for step := 1; ; step++ {
		root := newKillRoot(t, original)
		if !runKilled(t, root, "run", step) {
			t.Logf("%d kills", step-1)
			break
		}
		if entries, _ := os.ReadDir(filepath.Join(root, ".taskrail", "runtime", "transactions")); len(entries) != 0 {
			runKilled(t, root, "recover", step%8+1)
		}
		if entries, _ := os.ReadDir(filepath.Join(root, ".taskrail", "runtime", "transactions")); len(entries) != 0 {
			if err := publishOrRecover(root, "recover"); err != nil {
				t.Errorf("step %d: recover: %v", step, err)
				continue
			}
		}
		got := readPlan(t, root)
		switch {
		case maps.Equal(got, original):
			outcomes["original"] = true
		case maps.Equal(got, candidate):
			outcomes["candidate"] = true
		default:
			t.Errorf("step %d left %q", step, got)
		}
	}
	if len(outcomes) != 2 {
		t.Fatalf("the kills only led to %v", outcomes)
	}
}

// Nothing leads back to a temporary file once the transaction is gone (T-585).
func TestRollbackRemovesATemporaryFile(t *testing.T) {
	durablefs.RequireDirectoryPublication(t)
	t.Cleanup(durablefs.ResetStageHooks)
	original := map[string]string{"config.yml": "old marker", "plan/old.md": "old", "plan/state.md": "old state"}
	rolledBack := false
	for step := 1; ; step++ {
		root := newKillRoot(t, original)
		durablefs.FailStageRemoval(step)
		err := publishOrRecover(root, "run")
		if err == nil {
			break
		}
		if entries, _ := os.ReadDir(filepath.Join(root, ".taskrail", "runtime", "transactions")); len(entries) != 0 {
			continue
		}
		rolledBack = true
		if got := readPlan(t, root); !maps.Equal(got, original) {
			t.Errorf("step %d left %q after %v", step, got, err)
		}
	}
	if !rolledBack {
		t.Fatal("no failure was rolled back")
	}
}
