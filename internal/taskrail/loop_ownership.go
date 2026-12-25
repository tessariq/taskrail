package taskrail

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/tessariq/taskrail/internal/repolock"
)

var loopChildEnvironmentNames = []string{
	"TASKRAIL",
	"TASKRAIL_EXECUTABLE_SHA256",
	"TASKRAIL_DELEGATION_ID",
	"TASKRAIL_DELEGATION_TOKEN",
}

var loopFollowupSequenceEnvironmentNames = []string{
	"TASKRAIL_FOLLOWUP_MAX",
	"TASKRAIL_FOLLOWUP_WIDTH",
	"TASKRAIL_FOLLOWUP_RANK",
}

// DelegatedInvocation reports whether this process carries any variable only a
// loop passes to its child. One leftover or empty variable counts, so a damaged
// delegated environment never passes for a direct operator. TASKRAIL alone does
// not count: operators set it to choose a binary.
func DelegatedInvocation() bool {
	for _, name := range append(loopChildEnvironmentNames, loopFollowupSequenceEnvironmentNames...) {
		if _, present := os.LookupEnv(name); present && name != "TASKRAIL" {
			return true
		}
	}
	return false
}

// refuseDelegatedWriter refuses a command a loop child may never run. Call it
// directly only where the refusal must precede reading an operand or a preview;
// acquireMutationLock covers every other writer.
func refuseDelegatedWriter(command string) error {
	if !DelegatedInvocation() {
		return nil
	}
	return WithMachineErrorCode(MachineCodeDelegatedRefused,
		fmt.Errorf("delegated loop children cannot invoke %s", command))
}

// acquireMutationLock is the only way this package takes a free repository lock;
// a recovery takeover makes the same check itself. A delegated child must join
// its loop's lock instead, so it is refused here even when no lock exists: an
// operator may have cleared a dead coordinator's lock while its child still runs
// (T-460).
func acquireMutationLock(ctx context.Context, request repolock.Request) (*repolock.Lock, error) {
	if err := refuseDelegatedWriter(request.Command); err != nil {
		return nil, err
	}
	return repolock.Acquire(ctx, request)
}

var loopExecutablePath = os.Executable

type loopStagedExecutable struct {
	Path      string
	guardPath string
	SHA256    string
	info      os.FileInfo
}

type loopOwnership struct {
	lock       *repolock.Lock
	executable loopStagedExecutable
	invocation string
	// executableChanged is the result of the last checkExecutable. Its caller
	// reports the change, so close does not report it again.
	executableChanged bool
}

// loopChildIdentity is the immutable executable identity plus the per-task
// delegation secret a later launcher passes only to its selected child.
type loopChildIdentity struct {
	Executable       string
	SHA256           string
	InvocationID     string
	Token            string
	FollowupSequence *repolock.FollowupSequence
}

// beginLoopOwnership takes the loop's one long-lived writer lock before it
// creates its private executable copy. Later loop stages perform semantic
// preflight and child execution while this ownership remains live.
func (s *Service) beginLoopOwnership(ctx context.Context) (*loopOwnership, error) {
	for _, name := range append(loopChildEnvironmentNames, loopFollowupSequenceEnvironmentNames...) {
		if _, present := os.LookupEnv(name); present {
			return nil, fmt.Errorf("loop refuses inherited %s", name)
		}
	}
	executable, err := loopExecutablePath()
	if err != nil {
		return nil, fmt.Errorf("resolve running executable: %w", err)
	}
	invocation, err := randomLoopInvocationID()
	if err != nil {
		return nil, err
	}
	lock, err := acquireMutationLock(ctx, repolock.Request{
		Repository:    s.paths.LockRepository(),
		Command:       "loop",
		TransactionID: invocation,
		Capability:    repolock.Capability{Commands: []string{"loop"}},
	})
	if err != nil {
		return nil, err
	}
	staged, err := stageLoopExecutable(s.paths.GitCommonDir, executable)
	if err != nil {
		return nil, errors.Join(err, lock.Release())
	}
	return &loopOwnership{lock: lock, executable: staged, invocation: invocation}, nil
}

// delegate rotates the child-only grant for the next selected task without
// releasing the loop lock or changing the staged executable identity. The
// caller must wait for the previous delegated child before rotating it.
func (o *loopOwnership) delegate(grant repolock.Capability) (loopChildIdentity, error) {
	if err := o.checkExecutable(); err != nil {
		return loopChildIdentity{}, err
	}
	delegation, err := o.lock.Delegate(o.executable.Path, o.executable.SHA256, grant)
	if err != nil {
		return loopChildIdentity{}, err
	}
	return loopChildIdentity{
		Executable: o.executable.Path, SHA256: o.executable.SHA256,
		InvocationID: o.invocation, Token: delegation.Token, FollowupSequence: delegation.Grant.FollowupSequence,
	}, nil
}

// checkExecutable returns an error unless the staged copy and its guard are
// provably unchanged. The caller must report it and stop the loop.
func (o *loopOwnership) checkExecutable() error {
	err := o.executable.validate()
	o.executableChanged = err != nil
	return err
}

// close removes the staged copy, releases the lock, and reports what failed, except
// a change that checkExecutable already found. A changed copy stays as evidence but
// does not keep the lock: Release deletes only the record with this loop's own
// random lock ID (T-487).
func (o *loopOwnership) close() []MachineViolation {
	violations := []MachineViolation{}
	if !o.executableChanged {
		if err := o.checkExecutable(); err != nil {
			violations = append(violations, MachineViolation{Code: "executable_changed", Message: err.Error()})
		} else if err := o.executable.remove(); err != nil {
			violations = append(violations, MachineViolation{Code: "executable_cleanup_failed", Message: err.Error()})
		}
	}
	if err := o.lock.Release(); err != nil {
		violations = append(violations, MachineViolation{Code: "lock_release_failed", Message: err.Error()})
	}
	return violations
}

// finish closes the ownership of a loop that is about to return report and err,
// and adds what the user has to know about the copy and the lock. A new violation
// fails a successful loop; one that already failed keeps its outcome.
func (o *loopOwnership) finish(report *LoopDiagnostic, err error) error {
	violations := o.close()
	if len(violations) == 0 && !o.executableChanged {
		return err
	}
	advice := "The mutation lock was released."
	if loopViolationReported(violations, "lock_release_failed") {
		advice = o.lockAdvice()
	}
	if o.executableChanged {
		advice = fmt.Sprintf("Do not run the changed staged executable %s. %s", o.executable.Path, advice)
	}
	if err != nil {
		for _, violation := range violations {
			err = fmt.Errorf("%w; %s: %s", err, violation.Code, violation.Message)
		}
		return fmt.Errorf("%w. %s", err, advice)
	}
	if len(violations) != 0 {
		report.MutationViolations = append(report.MutationViolations, violations...)
		report.NextAction = "Inspect the mutation violations first. " + report.NextAction
		switch report.Outcome {
		case "no_work", "iteration_limit":
			report.Outcome = "invalid_postflight"
		case "batch_pass":
			report.Outcome = "batch_partial"
		}
	}
	report.NextAction += " " + advice
	return nil
}

// lockAdvice says what to do about the lock after its release failed. It looks
// again, because `lock clear` needs a readable record and must not be suggested
// for another writer's lock.
func (o *loopOwnership) lockAdvice() string {
	status, err := repolock.Inspect(o.lock.Repository())
	switch {
	case err != nil:
		return fmt.Sprintf("The mutation lock may still be held, and `taskrail lock clear` cannot clear a lock record that it cannot read. Make sure that no Taskrail process is running in any linked worktree, then remove %s.", repolock.LockPath(o.lock.Repository()))
	case !status.Held:
		return "No mutation lock is held, but its record disappeared while the loop ran, so another writer may have run."
	case status.Owner.LockID != o.lock.Owner().LockID:
		return fmt.Sprintf("Lock %s belongs to another writer, not to this loop. Inspect it with `taskrail lock status`.", status.Owner.LockID)
	}
	return fmt.Sprintf("The mutation lock is still held. Fix the cause that lock_release_failed names, check the lock with `taskrail lock status`, then run `taskrail lock clear %s --expect-sha256 %s`.", status.Owner.LockID, status.SHA256)
}

func randomLoopInvocationID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate loop invocation id: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

func stageLoopExecutable(gitCommonDir, source string) (loopStagedExecutable, error) {
	if !filepath.IsAbs(gitCommonDir) {
		return loopStagedExecutable{}, errors.New("loop requires an absolute Git common directory")
	}
	resolved, err := filepath.EvalSymlinks(source)
	if err != nil {
		return loopStagedExecutable{}, fmt.Errorf("resolve running executable %s: %w", source, err)
	}
	input, err := os.Open(resolved)
	if err != nil {
		return loopStagedExecutable{}, fmt.Errorf("open running executable %s: %w", resolved, err)
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return loopStagedExecutable{}, fmt.Errorf("stat running executable %s: %w", resolved, err)
	}
	if !info.Mode().IsRegular() {
		return loopStagedExecutable{}, fmt.Errorf("running executable %s is not a regular file", resolved)
	}
	expected, err := executableFileDigest(input)
	if err != nil {
		return loopStagedExecutable{}, fmt.Errorf("hash running executable %s: %w", resolved, err)
	}
	if _, err := input.Seek(0, io.SeekStart); err != nil {
		return loopStagedExecutable{}, fmt.Errorf("rewind running executable %s: %w", resolved, err)
	}

	dir := filepath.Join(gitCommonDir, "taskrail", "executables")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return loopStagedExecutable{}, fmt.Errorf("create loop executable directory: %w", err)
	}
	// A killed coordinator cannot clean its copy. Never reuse that path or
	// remove it on behalf of another invocation, even for identical bytes.
	stageID, err := randomLoopInvocationID()
	if err != nil {
		return loopStagedExecutable{}, err
	}
	path := stagedLoopExecutablePath(dir, expected+"-"+stageID, resolved, runtime.GOOS)
	output, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700)
	if err != nil {
		return loopStagedExecutable{}, fmt.Errorf("stage loop executable %s: %w", path, err)
	}
	remove := func(err error) (loopStagedExecutable, error) {
		_ = output.Close()
		_ = os.Remove(path)
		return loopStagedExecutable{}, err
	}
	digest := sha256.New()
	if _, err := io.Copy(io.MultiWriter(output, digest), input); err != nil {
		return remove(fmt.Errorf("copy running executable: %w", err))
	}
	if err := output.Sync(); err != nil {
		return remove(fmt.Errorf("sync staged executable: %w", err))
	}
	if err := output.Close(); err != nil {
		_ = os.Remove(path)
		return loopStagedExecutable{}, fmt.Errorf("close staged executable: %w", err)
	}
	actual := hex.EncodeToString(digest.Sum(nil))
	if actual != expected {
		_ = os.Remove(path)
		return loopStagedExecutable{}, errors.New("running executable changed while it was staged")
	}
	return loopStageVerifiedExecutable(path, expected)
}

// loopStageVerifiedExecutable rehashes the closed staged copy and pins it with
// a hard-link guard; any failure removes the copy so no unverified path stays.
func loopStageVerifiedExecutable(path, expected string) (loopStagedExecutable, error) {
	verified, err := repolock.ExecutableDigest(path)
	if err != nil {
		_ = os.Remove(path)
		return loopStagedExecutable{}, fmt.Errorf("verify staged executable: %w", err)
	}
	if verified != expected {
		_ = os.Remove(path)
		return loopStagedExecutable{}, errors.New("staged executable digest changed after copy")
	}
	stagedInfo, err := os.Lstat(path)
	if err != nil || !stagedInfo.Mode().IsRegular() {
		_ = os.Remove(path)
		return loopStagedExecutable{}, fmt.Errorf("inspect staged executable: %w", err)
	}
	guardPath, err := loopStagingGuard(path)
	if err != nil {
		_ = os.Remove(path)
		return loopStagedExecutable{}, err
	}
	guardInfo, err := os.Lstat(guardPath)
	if err != nil || !guardInfo.Mode().IsRegular() || !os.SameFile(stagedInfo, guardInfo) {
		_ = os.Remove(guardPath)
		_ = os.Remove(path)
		return loopStagedExecutable{}, fmt.Errorf("inspect staged executable guard: %w", err)
	}
	return loopStagedExecutable{Path: path, guardPath: guardPath, SHA256: expected, info: stagedInfo}, nil
}

func stagedLoopExecutablePath(dir, digest, source, goos string) string {
	name := digest
	if goos == "windows" {
		name += filepath.Ext(source)
	}
	return filepath.Join(dir, name)
}

func executableFileDigest(file *os.File) (string, error) {
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func loopStagingGuard(path string) (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate staged executable guard: %w", err)
	}
	guard := path + ".owner-" + hex.EncodeToString(raw[:])
	if err := os.Link(path, guard); err != nil {
		return "", fmt.Errorf("link staged executable guard: %w", err)
	}
	return guard, nil
}

func (e loopStagedExecutable) remove() error {
	if err := e.validate(); err != nil {
		return err
	}
	if err := removeStagedLoopFile(e.Path); err != nil {
		return fmt.Errorf("remove staged executable %s: %w", e.Path, err)
	}
	if err := removeStagedLoopFile(e.guardPath); err != nil {
		return fmt.Errorf("remove staged executable guard %s: %w", e.guardPath, err)
	}
	return nil
}

// removeStagedLoopFile retries on Windows, where a virus scanner can briefly keep a
// program that just ran from being removed. That must not fail a finished loop.
func removeStagedLoopFile(path string) error {
	err := os.Remove(path)
	for attempt := 0; err != nil && runtime.GOOS == "windows" && attempt < 20; attempt++ {
		time.Sleep(100 * time.Millisecond)
		err = os.Remove(path)
	}
	return err
}

func (e loopStagedExecutable) validate() error {
	info, err := os.Lstat(e.Path)
	if err != nil {
		return fmt.Errorf("inspect staged executable: %w", err)
	}
	if !info.Mode().IsRegular() || !os.SameFile(info, e.info) {
		return fmt.Errorf("refuse changed staged executable %s", e.Path)
	}
	guard, err := os.Lstat(e.guardPath)
	if err != nil || !guard.Mode().IsRegular() || !os.SameFile(info, guard) || !os.SameFile(guard, e.info) {
		return fmt.Errorf("refuse changed staged executable guard %s", e.guardPath)
	}
	digest, err := repolock.ExecutableDigest(e.Path)
	if err != nil || digest != e.SHA256 {
		return fmt.Errorf("refuse changed staged executable %s", e.Path)
	}
	return nil
}
