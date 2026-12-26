package repolock

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// The mutation lock coordinates separate processes, not goroutines, so the
// contention tests re-exec this test binary as a real second process
// (specs/v0.5.0.md#repository-discovery-locking-and-recovery). That observes the
// native filesystem lock rather than asserting on scheduler timing.
const (
	helperModeEnv        = "REPOLOCK_HELPER_MODE"
	helperRootEnv        = "REPOLOCK_HELPER_ROOT"
	helperGitCommonEnv   = "REPOLOCK_HELPER_GIT_COMMON_DIR"
	helperStorageModeEnv = "REPOLOCK_HELPER_STORAGE_MODE"
	helperTokenEnv       = "REPOLOCK_HELPER_TOKEN"
	helperExecDigestEnv  = "REPOLOCK_HELPER_EXECUTABLE_SHA256"
)

// TestRepolockHelperProcess is not a test: it is the entry point the contention
// tests re-exec. It runs only when the mode variable is set, prints one line of
// evidence to stdout, and always exits zero so the parent asserts on that line.
func TestRepolockHelperProcess(t *testing.T) {
	mode := os.Getenv(helperModeEnv)
	if mode == "" {
		t.Skip("helper process entry point; runs only when re-executed")
	}
	repo := Repository{
		Root:         os.Getenv(helperRootEnv),
		GitCommonDir: os.Getenv(helperGitCommonEnv),
		Mode:         StorageMode(os.Getenv(helperStorageModeEnv)),
	}

	switch mode {
	case "acquire":
		lock, err := Acquire(context.Background(), Request{
			Repository: repo,
			Command:    "start",
			Capability: Capability{Commands: []string{"start"}, TaskFields: []string{"status"}},
		})
		if err != nil {
			os.Stdout.WriteString("refused: " + err.Error() + "\n")
			return
		}
		_ = lock.Release()
		os.Stdout.WriteString("acquired\n")
	case "join":
		joined, err := Join(JoinRequest{
			Repository:       repo,
			Command:          "complete",
			Token:            os.Getenv(helperTokenEnv),
			ExecutableSHA256: os.Getenv(helperExecDigestEnv),
			Grant: Capability{
				SelectedTask: "T-1",
				Writes:       []string{"planning/tasks/T-1.md", "planning/STATE.md"},
			},
			Capability: childCapability(),
		})
		if err != nil {
			os.Stdout.WriteString("refused: " + err.Error() + "\n")
			return
		}
		os.Stdout.WriteString("joined: " + joined.Owner().LockID + "\n")
	case "own":
		// Hold a delegated lock until the parent kills this process.
		_, delegation := acquireDelegating(t, repo, os.Args[0])
		os.Stdout.WriteString("owned: " + delegation.Token + " " + delegation.ExecutableSHA256 + "\n")
		_, _ = os.Stdin.Read(make([]byte, 1))
	default:
		os.Stdout.WriteString("unknown mode\n")
	}
}

func helperCommand(repo Repository, mode string, extra ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestRepolockHelperProcess$")
	cmd.Env = append(os.Environ(),
		helperModeEnv+"="+mode,
		helperRootEnv+"="+repo.Root,
		helperGitCommonEnv+"="+repo.GitCommonDir,
		helperStorageModeEnv+"="+string(repo.Mode),
	)
	cmd.Env = append(cmd.Env, extra...)
	return cmd
}

func runHelper(t *testing.T, repo Repository, mode string, extra ...string) string {
	t.Helper()
	cmd := helperCommand(repo, mode, extra...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("helper process failed: %v\n%s", err, out)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "acquired") || strings.HasPrefix(line, "refused: ") || strings.HasPrefix(line, "joined: ") {
			return line
		}
	}
	t.Fatalf("helper process produced no verdict:\n%s", out)
	return ""
}

func TestSecondProcessRefusesAHeldLockWithoutMutatingIt(t *testing.T) {
	repo := committedRepo(t)
	lock := acquire(t, repo)
	before := readLockBytes(t, repo)

	verdict := runHelper(t, repo, "acquire")
	if !strings.HasPrefix(verdict, "refused: ") {
		t.Fatalf("second process verdict = %q, want a refusal", verdict)
	}
	if got := readLockBytes(t, repo); !slices.Equal(got, before) {
		t.Fatal("the refused second process rewrote the lock file")
	}
	if lock.Owner().PID != os.Getpid() {
		t.Fatalf("owner pid = %d, want this process", lock.Owner().PID)
	}
}

// A linked worktree resolves the same Git common directory, so a writer running
// there must contend with this one rather than take a second lock.
func TestLinkedWorktreeSharesTheSameLock(t *testing.T) {
	repo := committedRepo(t)
	acquire(t, repo)

	linked := Repository{
		Root:         t.TempDir(),
		GitCommonDir: repo.GitCommonDir,
		Mode:         ModeCommitted,
	}
	if LockPath(linked) != LockPath(repo) {
		t.Fatalf("linked worktree resolved %q, want the shared %q", LockPath(linked), LockPath(repo))
	}
	if verdict := runHelper(t, linked, "acquire"); !strings.HasPrefix(verdict, "refused: ") {
		t.Fatalf("linked-worktree verdict = %q, want a refusal", verdict)
	}
}

func TestAnotherProcessAcquiresAfterRelease(t *testing.T) {
	repo := committedRepo(t)
	lock, err := Acquire(context.Background(), writerRequest(repo))
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("release: %v", err)
	}
	if verdict := runHelper(t, repo, "acquire"); verdict != "acquired" {
		t.Fatalf("verdict after release = %q, want acquired", verdict)
	}
}

func TestDelegatedChildProcessJoinsWithoutReleasingTheLock(t *testing.T) {
	repo := committedRepo(t)
	lock, delegation := acquireDelegating(t, repo, stageExecutable(t, "taskrail-bytes"))
	before := readLockBytes(t, repo)

	verdict := runHelper(t, repo, "join",
		helperTokenEnv+"="+delegation.Token,
		helperExecDigestEnv+"="+delegation.ExecutableSHA256,
	)
	if verdict != "joined: "+lock.Owner().LockID {
		t.Fatalf("delegated child verdict = %q, want a join on %s", verdict, lock.Owner().LockID)
	}
	if got := readLockBytes(t, repo); !slices.Equal(got, before) {
		t.Fatal("the delegated child mutated the lock file")
	}

	// An unrelated writer in that same child position still refuses: joining is
	// gated on the token, not on being a descendant.
	unrelated := runHelper(t, repo, "join",
		helperTokenEnv+"="+strings.Repeat("c", 64),
		helperExecDigestEnv+"="+delegation.ExecutableSHA256,
	)
	if !strings.HasPrefix(unrelated, "refused: ") {
		t.Fatalf("unrelated child verdict = %q, want a refusal", unrelated)
	}
	if verdict := runHelper(t, repo, "acquire"); !strings.HasPrefix(verdict, "refused: ") {
		t.Fatalf("unrelated loop verdict = %q, want a refusal", verdict)
	}
}

// T-430: a killed owner cannot run postflight, so its orphans lose the authority
// to join even though the lock record and token survive it.
func TestJoinRefusesOnceTheOwnerProcessIsKilled(t *testing.T) {
	repo := committedRepo(t)
	owner, token, digest := startOwner(t, repo)
	join := func() string {
		return runHelper(t, repo, "join", helperTokenEnv+"="+token, helperExecDigestEnv+"="+digest)
	}
	if verdict := join(); !strings.HasPrefix(verdict, "joined: ") {
		t.Fatalf("verdict with a live owner = %q, want a join", verdict)
	}
	record, _, err := readOwner(LockPath(repo))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		// A PID namespace hides a live owner's pid, so an unknown pid alone
		// must not read as death.
		hidden := record
		hidden.PID = deadPID(t)
		rewriteLockInPlace(t, repo, hidden)
		if verdict := join(); !strings.HasPrefix(verdict, "joined: ") {
			t.Fatalf("verdict with a live owner's pid hidden = %q, want a join", verdict)
		}
		rewriteLockInPlace(t, repo, record)
	}

	// On Windows an open handle keeps an exited process's pid resolvable.
	pinned, err := os.FindProcess(owner.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pinned.Release() }()
	if err := owner.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = owner.Wait()
	before := readLockBytes(t, repo)
	if verdict := join(); !strings.HasPrefix(verdict, "refused: ") || !strings.Contains(verdict, "no longer running") {
		t.Fatalf("verdict after the owner was killed = %q, want a dead-owner refusal", verdict)
	}
	if got := readLockBytes(t, repo); !slices.Equal(got, before) {
		t.Fatal("the refused orphan changed the lock record")
	}
	if runtime.GOOS != "windows" {
		reused := record
		reused.PID = os.Getpid()
		rewriteLockInPlace(t, repo, reused)
		if verdict := join(); !strings.HasPrefix(verdict, "refused: ") {
			t.Fatalf("verdict after the dead owner's pid was reused = %q, want a refusal", verdict)
		}
	}

	// Another host's owner is never inferred dead from here.
	remote := record
	remote.Host = "a-host-that-is-not-this-one"
	rewriteLockInPlace(t, repo, remote)
	if verdict := join(); !strings.HasPrefix(verdict, "joined: ") {
		t.Fatalf("verdict for an owner on another host = %q, want a join", verdict)
	}
}

// T-527: a process that has the recorded pid blocks recovery only while it can be
// the owner.
func TestClearTellsAReusedPIDFromALiveOwner(t *testing.T) {
	const longAgo = "2001-02-03T04:05:06Z"
	clearObserved := func(t *testing.T, repo Repository) error {
		t.Helper()
		status, err := Inspect(repo)
		if err != nil || !status.Held {
			t.Fatalf("inspect: %+v, %v", status, err)
		}
		_, err = Clear(clearRequest(repo, status.Owner.LockID, status.SHA256))
		return err
	}
	t.Run("a newer process has the pid", func(t *testing.T) {
		repo := committedRepo(t)
		owner := thisHostOwner(t, repo, os.Getpid())
		owner.StartedAt = longAgo
		writeRawLock(t, repo, owner)
		if err := clearObserved(t, repo); err != nil {
			t.Fatalf("clear a lock whose pid was reused: %v", err)
		}
	})
	t.Run("the killed owner was not reaped", func(t *testing.T) {
		repo := committedRepo(t)
		owner, _, _ := startOwner(t, repo)
		if err := clearObserved(t, repo); !errors.Is(err, ErrLiveOwner) {
			t.Fatalf("clear a running owner error = %v, want ErrLiveOwner", err)
		}
		if err := owner.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		// The kill takes effect asynchronously, and waiting would reap the owner.
		deadline := time.Now().Add(10 * time.Second)
		err := clearObserved(t, repo)
		for errors.Is(err, ErrLiveOwner) && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
			err = clearObserved(t, repo)
		}
		if err != nil {
			t.Fatalf("clear the lock of an unreaped owner: %v", err)
		}
	})
	if runtime.GOOS == "windows" {
		return
	}
	// A clock that was set forward while the owner runs makes it look newer than
	// its own lock on Linux. The kernel lock has to outweigh that.
	for name, take := range map[string]func(*testing.T, Repository){
		"a live writer looks newer": func(t *testing.T, repo Repository) { acquire(t, repo) },
		"a live recovery looks newer": func(t *testing.T, repo Repository) {
			old := staleOwner(repo, deadPID(t))
			raw := writeRawLock(t, repo, old)
			testHookBeforeTakeOverReplace = func() {
				staged, err := filepath.Glob(LockPath(repo) + ".staging-*")
				if err != nil || len(staged) != 1 || kernelLockFree(staged[0]) {
					t.Errorf("staged records %q, %v: want one that is held before it is published", staged, err)
				}
			}
			t.Cleanup(func() { testHookBeforeTakeOverReplace = nil })
			lock, err := TakeOver(context.Background(), clearRequest(repo, old.LockID, sha256Hex(raw)), writerRequest(repo))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = lock.Release() })
		},
		"a live loop looks newer": func(t *testing.T, repo Repository) { acquireDelegating(t, repo, os.Args[0]) },
	} {
		t.Run(name, func(t *testing.T) {
			repo := committedRepo(t)
			take(t, repo)
			record, _, err := readOwner(LockPath(repo))
			if err != nil {
				t.Fatal(err)
			}
			record.StartedAt = longAgo
			rewriteLockInPlace(t, repo, record)
			if err := clearObserved(t, repo); !errors.Is(err, ErrLiveOwner) {
				t.Fatalf("clear a live owner error = %v, want ErrLiveOwner", err)
			}
		})
	}
}

// startOwner runs a process that holds a delegated lock until it is killed.
func startOwner(t *testing.T, repo Repository) (owner *exec.Cmd, token, digest string) {
	t.Helper()
	owner = helperCommand(repo, "own")
	stdin, err := owner.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := owner.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stdin.Close(); _ = owner.Process.Kill(); _ = owner.Wait() })
	if _, err := fmt.Fscanf(stdout, "owned: %s %s\n", &token, &digest); err != nil {
		t.Fatalf("read owner delegation: %v", err)
	}
	return owner, token, digest
}

// rewriteLockInPlace keeps the lock file's identity, unlike a republished record.
func rewriteLockInPlace(t *testing.T, repo Repository, owner Owner) {
	t.Helper()
	data, err := json.Marshal(owner)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(LockPath(repo), data, lockFileMode); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseAfterAnInterruptedProcessIsNotAutomatic(t *testing.T) {
	repo := committedRepo(t)
	// Simulate the abrupt-death case the protocol refuses to paper over: a lock
	// file with no live owner. The next process must still refuse.
	writeRawLock(t, repo, Owner{
		LockID:         strings.Repeat("d", 32),
		Command:        "verify",
		PID:            1 << 30,
		Host:           "gone",
		StartedAt:      "2001-02-03T04:05:06Z",
		RepositoryRoot: repo.Root,
		StorageMode:    ModeCommitted,
		StorageRoot:    repo.Root,
	})
	if verdict := runHelper(t, repo, "acquire"); !strings.HasPrefix(verdict, "refused: ") {
		t.Fatalf("verdict against an abandoned lock = %q, want a refusal", verdict)
	}
	if _, err := os.Stat(LockPath(repo)); err != nil {
		t.Fatalf("the abandoned lock was auto-cleared: %v", err)
	}
}

func TestLockRootIsCreatedOnlyByAcquisition(t *testing.T) {
	repo := nonGitRepo(t)
	if _, err := Inspect(repo); err != nil {
		t.Fatalf("inspect: %v", err)
	}
	runtime := filepath.Join(repo.Root, ".taskrail", "runtime")
	if _, err := os.Stat(runtime); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read-only inspection created %s: %v", runtime, err)
	}
	acquire(t, repo)
	if _, err := os.Stat(runtime); err != nil {
		t.Fatalf("acquisition did not create the runtime lock root: %v", err)
	}
}
