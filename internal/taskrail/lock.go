package taskrail

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/tessariq/taskrail/internal/durablefs"
	"github.com/tessariq/taskrail/internal/repolock"
)

// The operator lock surface over the repository mutation lock protocol
// (specs/v0.5.0.md#repository-discovery-locking-and-recovery): read-only
// inspection and a guarded compare-and-delete for abandoned locks. PID, host,
// and age are evidence, never a lease, so nothing here clears a lock by
// itself; `lock clear` acts only on the operator's exact observation and still
// refuses an owner that may be running on this host.

// LockStatusResult is the companion's LockStatusResult: absence, or the exact
// owner metadata and the raw lock-file digest the operator compares against
// when clearing.
type LockStatusResult struct {
	Held   bool            `json:"held"`
	SHA256 *string         `json:"sha256"`
	Owner  *repolock.Owner `json:"owner"`
}

// LockClearResult is the companion's LockClearResult. Cleared is a boolean
// that is only ever published as true: a clear that does not happen is an
// error envelope, not a false result.
type LockClearResult struct {
	LockID      string `json:"lock_id"`
	Cleared     bool   `json:"cleared"`
	PriorSHA256 string `json:"prior_sha256"`
}

// lockDigestPattern is the lower-case 64-hex SHA-256 grammar lock digests use.
var lockDigestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// lockRepository maps the discovered storage context onto the lock protocol's
// explicit repository: the same roots, mode, and Git-common identity every
// writer's lock resolves through, so inspection and clearing always address
// the lock a writer would contend with.
func (s *Service) lockRepository() repolock.Repository {
	mode := repolock.ModeCommitted
	if s.paths.Storage.Mode == StorageLocal {
		mode = repolock.ModeLocal
	}
	return repolock.Repository{Root: s.paths.RepoRoot, GitCommonDir: s.paths.GitCommonDir, Mode: mode}
}

// LockStatus reports the repository mutation lock without taking it and
// without writing anything. Unreadable lock metadata is a refusal — the bytes
// stay exactly where they are for the operator to inspect.
func (s *Service) LockStatus() (LockStatusResult, error) {
	before, err := s.observeLockRecovery()
	if err != nil {
		return LockStatusResult{}, err
	}
	status, err := repolock.Inspect(s.lockRepository())
	if err != nil {
		if errors.Is(err, repolock.ErrMalformed) {
			return LockStatusResult{}, unreadableLockError(err)
		}
		return LockStatusResult{}, err
	}
	result := LockStatusResult{Held: status.Held}
	if status.Held {
		result.SHA256 = &status.SHA256
		result.Owner = status.Owner
	}
	after, err := s.observeLockRecovery()
	if err != nil {
		return LockStatusResult{}, err
	}
	if !before.Same(after) {
		return LockStatusResult{}, WithMachineFailure(
			MachineFailure{Code: MachineCodeRecoveryPending, Recovery: canonicalRecovery(s.paths, after)},
			fmt.Errorf("retained transaction state changed while the repository mutation lock was inspected"))
	}
	return result, nil
}

// observeLockRecovery keeps status admitted for every retained transaction
// state, parseable or not. `recover` refuses an abandoned lock and sends the
// operator here for the operands that get past it, so a fence this binary
// cannot classify must not be able to withhold them — and withholding protects
// nothing, since the bytes status publishes are the lock file's alone. Only an
// unreadable or moving transactions tree refuses, because a tree in motion means
// a writer still is.
func (s *Service) observeLockRecovery() (durablefs.TreeSnapshot, error) {
	current, err := observeRecovery(s.paths)
	if err != nil {
		return durablefs.TreeSnapshot{}, recoveryUnreadable(s.paths, err)
	}
	return current, nil
}

// LockClear removes exactly the named, unchanged lock the operator observed.
// Refusals map onto the command's registered codes: malformed operands are
// argument failures (the digest operand's own grammar is invalid_digest), an
// absent lock means the expected digest names nothing present, bytes that
// moved on since the observation are source_changed, and an owner that
// may be running on this host is lock_held.
func (s *Service) LockClear(lockID, expectSHA256 string) (LockClearResult, error) {
	if !transactionIDPattern.MatchString(lockID) {
		return LockClearResult{}, invalidArgumentsf("lock id %q is not a lower-case 32-hex id", lockID)
	}
	if !lockDigestPattern.MatchString(expectSHA256) {
		return LockClearResult{}, WithMachineErrorCode(MachineCodeInvalidDigest,
			fmt.Errorf("expected digest %q is not a lower-case 64-hex digest", expectSHA256))
	}
	prior, err := repolock.Clear(repolock.ClearRequest{
		Repository:   s.lockRepository(),
		LockID:       lockID,
		ExpectSHA256: expectSHA256,
	})
	if err != nil {
		return LockClearResult{}, mapLockClearError(err)
	}
	return LockClearResult{LockID: lockID, Cleared: true, PriorSHA256: prior}, nil
}

// unreadableLockError names the manual step, because no command acts on a lock
// record that it cannot read. The cause names the file.
func unreadableLockError(err error) error {
	return WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf(
		"repository mutation lock metadata is unreadable: %w; make sure that no Taskrail process is running in any linked worktree, then move this file to another place", err))
}

func mapLockClearError(err error) error {
	switch {
	case errors.Is(err, repolock.ErrNotHeld):
		return WithMachineErrorCode(MachineCodeInvalidDigest,
			fmt.Errorf("no repository mutation lock is present, so the expected digest names nothing: %w", err))
	case errors.Is(err, repolock.ErrChanged):
		return WithMachineErrorCode(MachineCodeSourceChanged, err)
	case errors.Is(err, repolock.ErrLiveOwner):
		return WithMachineErrorCode(MachineCodeLockHeld, fmt.Errorf("%w; %s", err, lockStatusHint))
	case errors.Is(err, repolock.ErrMalformed):
		return unreadableLockError(err)
	default:
		return err
	}
}
