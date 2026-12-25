package taskrail

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/tessariq/taskrail/internal/repolock"
)

func TestLoopOwnershipPinsOneExecutableAndRetainsItsLock(t *testing.T) {
	clearLoopChildEnvironment(t)
	_, svc := loopFixture(t)
	executable := filepath.Join(t.TempDir(), "taskrail")
	if err := os.WriteFile(executable, []byte("pinned taskrail bytes"), 0o755); err != nil {
		t.Fatalf("write executable: %v", err)
	}
	original := loopExecutablePath
	loopExecutablePath = func() (string, error) { return executable, nil }
	t.Cleanup(func() { loopExecutablePath = original })

	ownership, err := svc.beginLoopOwnership(context.Background())
	if err != nil {
		t.Fatalf("begin loop ownership: %v", err)
	}
	defer func() { _ = ownership.close() }()

	if !filepath.IsAbs(ownership.executable.Path) {
		t.Fatalf("staged executable path = %q, want absolute", ownership.executable.Path)
	}
	if got, err := repolock.ExecutableDigest(ownership.executable.Path); err != nil || got != ownership.executable.SHA256 {
		t.Fatalf("staged executable digest = %q, %v; want %q", got, err, ownership.executable.SHA256)
	}
	status, err := repolock.Inspect(svc.paths.LockRepository())
	if err != nil || !status.Held || status.Owner == nil {
		t.Fatalf("loop lock status = %+v, %v", status, err)
	}
	if status.Owner.Command != "loop" || status.Owner.TransactionID == nil {
		t.Fatalf("loop lock owner = %+v", status.Owner)
	}
	lockID := status.Owner.LockID

	first, err := ownership.delegate(svc.loopDelegationGrant("T-001-first"))
	if err != nil {
		t.Fatalf("delegate first task: %v", err)
	}
	if first.InvocationID != *status.Owner.TransactionID || first.Executable != ownership.executable.Path || first.SHA256 != ownership.executable.SHA256 {
		t.Fatalf("first child identity = %+v", first)
	}
	status, err = repolock.Inspect(svc.paths.LockRepository())
	if err != nil || status.Owner == nil || status.Owner.ExecutableSHA256 == nil || *status.Owner.ExecutableSHA256 != first.SHA256 || status.Owner.DelegationDigest == nil {
		t.Fatalf("delegated loop lock status = %+v, %v", status, err)
	}
	if got := string(readBytes(t, repolock.LockPath(svc.paths.LockRepository()))); containsAny(got, first.Token) {
		t.Fatal("loop lock metadata leaked the child token")
	}
	join := repolock.JoinRequest{
		Repository: svc.paths.LockRepository(), Command: "complete", InvocationID: first.InvocationID, Token: first.Token, ExecutableSHA256: first.SHA256,
		Grant:      svc.loopDelegationGrant("T-001-first"),
		Capability: repolock.Capability{Commands: []string{"complete"}, TaskFields: []string{"status"}, SelectedTask: "T-001-first", Writes: []string{"planning/STATE.md", "planning/tasks/T-001-first.md"}},
	}
	if _, err := repolock.Join(join); err != nil {
		t.Fatalf("join first child: %v", err)
	}
	lockBefore := readBytes(t, repolock.LockPath(svc.paths.LockRepository()))
	for _, tc := range []struct {
		name   string
		mutate func(*repolock.JoinRequest)
	}{
		{name: "forged broad grant", mutate: func(req *repolock.JoinRequest) {
			req.Grant.Writes = append(req.Grant.Writes, "planning/tasks/T-009-forged.md")
		}},
		{name: "widened command", mutate: func(req *repolock.JoinRequest) {
			req.Command, req.Capability.Commands = "task release", []string{"task release"}
		}},
		{name: "widened task field", mutate: func(req *repolock.JoinRequest) {
			req.Capability.TaskFields = append(req.Capability.TaskFields, "loop_policy")
		}},
		{name: "another task", mutate: func(req *repolock.JoinRequest) {
			req.Capability.SelectedTask = "T-002-second"
			req.Capability.Writes = []string{"planning/STATE.md", "planning/tasks/T-002-second.md"}
		}},
		{name: "another verification artifact directory", mutate: func(req *repolock.JoinRequest) {
			req.Capability.Writes = append(req.Capability.Writes, "planning/artifacts/verify/T-002-second/report.json")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := join
			tc.mutate(&req)
			if _, err := repolock.Join(req); !errors.Is(err, repolock.ErrRefused) {
				t.Fatalf("widened loop grant join = %v, want refusal", err)
			}
			if got := readBytes(t, repolock.LockPath(svc.paths.LockRepository())); got != lockBefore {
				t.Fatal("refused loop grant join changed lock metadata")
			}
		})
	}

	second, err := ownership.delegate(svc.loopDelegationGrant("T-002-second"))
	if err != nil {
		t.Fatalf("delegate second task: %v", err)
	}
	if second.Token == first.Token || second.Executable != first.Executable || second.SHA256 != first.SHA256 {
		t.Fatalf("second child identity = %+v, first = %+v", second, first)
	}
	status, err = repolock.Inspect(svc.paths.LockRepository())
	if err != nil || !status.Held || status.Owner == nil || status.Owner.LockID != lockID {
		t.Fatalf("rotated loop lock status = %+v, %v", status, err)
	}
	if _, err := repolock.Join(repolock.JoinRequest{
		Repository: svc.paths.LockRepository(), Command: "complete", InvocationID: first.InvocationID, Token: first.Token, ExecutableSHA256: first.SHA256,
		Grant:      svc.loopDelegationGrant("T-001-first"),
		Capability: repolock.Capability{Commands: []string{"complete"}, TaskFields: []string{"status"}, SelectedTask: "T-001-first", Writes: []string{"planning/STATE.md", "planning/tasks/T-001-first.md"}},
	}); !errors.Is(err, repolock.ErrRefused) {
		t.Fatalf("old delegation join error = %v, want refusal", err)
	}

	staged := ownership.executable.Path
	if violations := ownership.close(); len(violations) != 0 {
		t.Fatalf("close loop ownership: %+v", violations)
	}
	if _, err := os.Lstat(staged); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("staged executable remains after close: %v", err)
	}
	status, err = repolock.Inspect(svc.paths.LockRepository())
	if err != nil || status.Held {
		t.Fatalf("loop lock after close = %+v, %v", status, err)
	}
}

func TestLoopOwnershipDelegatesFrozenFollowupSequence(t *testing.T) {
	clearLoopChildEnvironment(t)
	_, svc := loopFixture(t)
	ownership, err := svc.beginLoopOwnership(context.Background())
	if err != nil {
		t.Fatalf("begin loop ownership: %v", err)
	}
	t.Cleanup(func() { _ = ownership.close() })

	sequence := &repolock.FollowupSequence{Maximum: 9, Width: 4, Rank: 3}
	identity, err := ownership.delegate(svc.loopDelegationGrant("T-001-ready", sequence))
	if err != nil || identity.FollowupSequence == nil || *identity.FollowupSequence != *sequence {
		t.Fatalf("delegated sequence = %+v, %v; want %+v", identity.FollowupSequence, err, sequence)
	}
}

func TestStageLoopExecutableIsolatesInvocations(t *testing.T) {
	common := t.TempDir()
	source := filepath.Join(t.TempDir(), "taskrail")
	if err := os.WriteFile(source, []byte("source executable"), 0o755); err != nil {
		t.Fatal(err)
	}
	first, err := stageLoopExecutable(common, source)
	if err != nil {
		t.Fatal(err)
	}
	second, err := stageLoopExecutable(common, source)
	if err != nil {
		t.Fatalf("stage again without cleaning abandoned copy: %v", err)
	}
	if first.Path == second.Path || first.SHA256 != second.SHA256 {
		t.Fatalf("stages must have distinct paths and matching digests: %+v, %+v", first, second)
	}
	if err := second.remove(); err != nil {
		t.Fatal(err)
	}
	if err := first.validate(); err != nil {
		t.Fatalf("second invocation cleanup changed first copy: %v", err)
	}
	if err := first.remove(); err != nil {
		t.Fatal(err)
	}
}

func TestStageLoopExecutablePreservesLeftoversAndRefusesReplacementCleanup(t *testing.T) {
	common := t.TempDir()
	source := filepath.Join(t.TempDir(), "taskrail")
	if err := os.WriteFile(source, []byte("source executable"), 0o755); err != nil {
		t.Fatalf("write source: %v", err)
	}
	digest, err := repolock.ExecutableDigest(source)
	if err != nil {
		t.Fatalf("hash source: %v", err)
	}
	dir := filepath.Join(common, "taskrail", "executables")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("create stage directory: %v", err)
	}
	collision := filepath.Join(dir, digest)
	if err := os.WriteFile(collision, []byte("someone else's executable"), 0o700); err != nil {
		t.Fatalf("write collision: %v", err)
	}
	staged, err := stageLoopExecutable(common, source)
	if err != nil {
		t.Fatalf("stage executable beside legacy leftover: %v", err)
	}
	if got := string(readBytes(t, collision)); got != "someone else's executable" {
		t.Fatalf("collision bytes = %q", got)
	}
	if err := os.Remove(staged.Path); err != nil {
		t.Fatalf("replace staged executable: %v", err)
	}
	if err := os.WriteFile(staged.Path, []byte("replacement"), 0o700); err != nil {
		t.Fatalf("write replacement: %v", err)
	}
	if err := staged.remove(); err == nil {
		t.Fatal("cleanup removed a replacement staged executable")
	}
	if got := string(readBytes(t, staged.Path)); got != "replacement" {
		t.Fatalf("replacement bytes = %q", got)
	}
	if err := os.Remove(staged.Path); err != nil {
		t.Fatalf("replace staged executable with matching bytes: %v", err)
	}
	if err := os.WriteFile(staged.Path, []byte("source executable"), 0o700); err != nil {
		t.Fatalf("write matching replacement: %v", err)
	}
	if err := staged.remove(); err == nil {
		t.Fatal("cleanup removed a same-byte replacement staged executable")
	}
}

func TestStagedLoopExecutablePathPreservesWindowsSuffix(t *testing.T) {
	dir := filepath.Join("git", "taskrail", "executables")
	digest := "0123456789abcdef"
	for _, tc := range []struct {
		name   string
		goos   string
		source string
		want   string
	}{
		{name: "windows executable", goos: "windows", source: filepath.Join("bin", "taskrail.exe"), want: digest + ".exe"},
		{name: "windows uppercase suffix", goos: "windows", source: filepath.Join("bin", "taskrail.EXE"), want: digest + ".EXE"},
		{name: "unix executable", goos: "linux", source: filepath.Join("bin", "taskrail"), want: digest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := stagedLoopExecutablePath(dir, digest, tc.source, tc.goos)
			if got != filepath.Join(dir, tc.want) {
				t.Fatalf("staged executable path = %q, want %q", got, filepath.Join(dir, tc.want))
			}
		})
	}
}

func TestLoopOwnershipRefusesToRotateAfterStagedBytesChange(t *testing.T) {
	clearLoopChildEnvironment(t)
	_, svc := loopFixture(t)
	executable := filepath.Join(t.TempDir(), "taskrail")
	const original = "pinned taskrail bytes"
	if err := os.WriteFile(executable, []byte(original), 0o755); err != nil {
		t.Fatalf("write executable: %v", err)
	}
	previous := loopExecutablePath
	loopExecutablePath = func() (string, error) { return executable, nil }
	t.Cleanup(func() { loopExecutablePath = previous })

	ownership, err := svc.beginLoopOwnership(context.Background())
	if err != nil {
		t.Fatalf("begin loop ownership: %v", err)
	}
	if _, err := ownership.delegate(svc.loopDelegationGrant("T-001-first")); err != nil {
		t.Fatalf("delegate first task: %v", err)
	}
	before, err := repolock.Inspect(svc.paths.LockRepository())
	if err != nil || before.Owner == nil {
		t.Fatalf("inspect first delegation: %+v, %v", before, err)
	}
	if err := os.WriteFile(ownership.executable.Path, []byte("changed executable bytes"), 0o700); err != nil {
		t.Fatalf("change staged executable: %v", err)
	}
	if _, err := ownership.delegate(svc.loopDelegationGrant("T-002-second")); err == nil {
		t.Fatal("rotated delegation after staged executable bytes changed")
	}
	after, err := repolock.Inspect(svc.paths.LockRepository())
	if err != nil || after.Owner == nil || after.Owner.ExecutableSHA256 == nil || *after.Owner.ExecutableSHA256 != *before.Owner.ExecutableSHA256 || *after.Owner.DelegationDigest != *before.Owner.DelegationDigest {
		t.Fatalf("changed executable rotated lock metadata: before=%+v after=%+v err=%v", before, after, err)
	}
	if err := os.WriteFile(ownership.executable.Path, []byte(original), 0o700); err != nil {
		t.Fatalf("restore staged executable: %v", err)
	}
	if violations := ownership.close(); len(violations) != 0 {
		t.Fatalf("close loop ownership: %+v", violations)
	}
}

// T-487: finish reports a changed copy or an unreleased lock with advice that
// works, fails a success, and keeps an earlier failure.
func TestLoopOwnershipFinishReportsWhatItCouldNotClose(t *testing.T) {
	makeReadOnly := func(t *testing.T, dir string) error {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("a read-only directory does not block removal here")
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
		return os.Chmod(dir, 0o500)
	}
	deleteCopy := func(_ *testing.T, o *loopOwnership, _ string) error { return os.Remove(o.executable.Path) }
	pinCopy := func(t *testing.T, o *loopOwnership, _ string) error {
		return makeReadOnly(t, filepath.Dir(o.executable.Path))
	}
	pinLock := func(t *testing.T, _ *loopOwnership, lockPath string) error {
		return makeReadOnly(t, filepath.Dir(lockPath))
	}
	damageLock := func(_ *testing.T, _ *loopOwnership, lockPath string) error {
		return os.WriteFile(lockPath, []byte("{}"), 0o644)
	}
	deleteLock := func(_ *testing.T, _ *loopOwnership, lockPath string) error { return os.Remove(lockPath) }
	otherID := strings.Repeat("a", 32)
	replaceLock := func(t *testing.T, o *loopOwnership, lockPath string) error {
		record := strings.Replace(readBytes(t, lockPath), o.lock.Owner().LockID, otherID, 1)
		return os.WriteFile(lockPath, []byte(record), 0o644)
	}
	const released = "The mutation lock was released."
	for _, test := range []struct {
		name          string
		damage        func(t *testing.T, o *loopOwnership, lockPath string) error
		outcome, want string
		code          string
		advice        string // may use the placeholders <id>, <digest> and <path> of the loop's lock
		lockRemains   bool
	}{
		{"changed copy after a success", deleteCopy, "iteration_limit", "invalid_postflight", "executable_changed", released, false},
		{"changed copy after a failure", deleteCopy, "child_failed", "child_failed", "executable_changed", released, false},
		{"copy that cannot be removed", pinCopy, "batch_pass", "batch_partial", "executable_cleanup_failed", released, false},
		{"lock that cannot be removed", pinLock, "no_work", "invalid_postflight", "lock_release_failed", "taskrail lock clear <id> --expect-sha256 <digest>", true},
		{"damaged lock", damageLock, "no_work", "invalid_postflight", "lock_release_failed", "remove <path>", true},
		{"lock of another writer", replaceLock, "no_work", "invalid_postflight", "lock_release_failed", "Lock " + otherID + " belongs to another writer", true},
		{"missing lock", deleteLock, "no_work", "invalid_postflight", "lock_release_failed", "No mutation lock is held", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			clearLoopChildEnvironment(t)
			_, svc := loopFixture(t)
			ownership, err := svc.beginLoopOwnership(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			lockPath := repolock.LockPath(svc.paths.LockRepository())
			advice := strings.NewReplacer("<id>", ownership.lock.Owner().LockID,
				"<digest>", promptDigest([]byte(readBytes(t, lockPath))), "<path>", lockPath).Replace(test.advice)
			if err := test.damage(t, ownership, lockPath); err != nil {
				t.Fatal(err)
			}
			report := LoopDiagnostic{Outcome: test.outcome, NextAction: "Continue."}

			if err := ownership.finish(&report, nil); err != nil {
				t.Fatal(err)
			}

			if len(report.MutationViolations) != 1 || report.MutationViolations[0].Code != test.code {
				t.Errorf("violations = %+v, want one %s", report.MutationViolations, test.code)
			}
			if report.Outcome != test.want {
				t.Errorf("outcome = %s, want %s", report.Outcome, test.want)
			}
			if !strings.Contains(report.NextAction, "Continue.") || !strings.Contains(report.NextAction, advice) {
				t.Errorf("next action %q, want the earlier advice and %q", report.NextAction, advice)
			}
			if _, err := os.Lstat(lockPath); (err == nil) != test.lockRemains {
				t.Errorf("lock record after finish: %v, want it to remain: %t", err, test.lockRemains)
			}
		})
	}
}

// T-487: a refusal keeps its machine code and gains everything finish could not close.
func TestLoopOwnershipFinishAddsEveryFailureToRefusal(t *testing.T) {
	clearLoopChildEnvironment(t)
	_, svc := loopFixture(t)
	ownership, err := svc.beginLoopOwnership(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	lockPath := repolock.LockPath(svc.paths.LockRepository())
	if err := os.WriteFile(lockPath, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(ownership.executable.Path); err != nil {
		t.Fatal(err)
	}
	var report LoopDiagnostic

	err = ownership.finish(&report, invalidArgumentsf("refused"))

	if code := MachineFailureFor(err).Code; code != MachineCodeInvalidArguments {
		t.Errorf("refusal code = %s, want invalid_arguments", code)
	}
	for _, want := range []string{"refused", "executable_changed", "lock_release_failed", "Do not run the changed staged executable ", "remove " + lockPath} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal = %v, want it to contain %q", err, want)
		}
	}
	if report.Outcome != "" {
		t.Errorf("outcome = %s, want none for a refusal", report.Outcome)
	}
	if _, err := os.Lstat(lockPath); err != nil {
		t.Errorf("damaged lock record after finish: %v, want it to remain", err)
	}
}

// T-487: a lock that the loop cannot hand to its next child is no changed executable.
func TestLoopIterationNamesALockItCannotDelegate(t *testing.T) {
	clearLoopChildEnvironment(t)
	repo, svc := loopFixture(t)
	writeTask(t, repo, "T-001-ready", "Ready", "todo", "high", "specs/v0.1.0.md#summary", nil)
	setLoopPolicy(t, repo, "T-001-ready", "allow", "independent work")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "allow task")
	snapshot, err := svc.LoopPreflight(LoopInvocation{MaxIterations: 1, Child: []string{"not-run"}})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.prompt, err = svc.freezeLoopPrompt(snapshot); err != nil {
		t.Fatal(err)
	}
	ownership, err := svc.beginLoopOwnership(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ownership.close() })
	if err := os.WriteFile(repolock.LockPath(svc.paths.LockRepository()), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	iteration, completed, mutation, _ := svc.runLoopIteration(context.Background(), snapshot, ownership, TaskLoopRow{TaskID: "T-001-ready"})

	if completed != 0 || iteration.Outcome != "invalid_postflight" || len(mutation) != 1 || mutation[0].Code != "lock_delegation_failed" {
		t.Fatalf("iteration = %+v, completed %d, violations %+v", iteration, completed, mutation)
	}
}

func TestLoopOwnershipRefusesInheritedChildIdentity(t *testing.T) {
	for _, name := range append(loopChildEnvironmentNames, loopFollowupSequenceEnvironmentNames...) {
		t.Run(name, func(t *testing.T) {
			clearLoopChildEnvironment(t)
			_, svc := loopFixture(t)
			t.Setenv(name, "conflicting")

			if _, err := svc.beginLoopOwnership(context.Background()); err == nil {
				t.Fatal("begin loop ownership accepted inherited child identity")
			}
		})
	}
}

func clearLoopChildEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range append(loopChildEnvironmentNames, loopFollowupSequenceEnvironmentNames...) {
		value, present := os.LookupEnv(name)
		if err := os.Unsetenv(name); err != nil {
			t.Fatalf("unset %s: %v", name, err)
		}
		if present {
			t.Cleanup(func() { _ = os.Setenv(name, value) })
		}
	}
}

func containsAny(text string, values ...string) bool {
	for _, value := range values {
		if value != "" && len(value) <= len(text) {
			for i := 0; i+len(value) <= len(text); i++ {
				if text[i:i+len(value)] == value {
					return true
				}
			}
		}
	}
	return false
}
