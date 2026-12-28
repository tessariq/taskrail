package taskrail

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tessariq/taskrail/internal/durablefs"
	"github.com/tessariq/taskrail/internal/durabletx"
	"github.com/tessariq/taskrail/internal/repolock"
)

// lockStatusHint ends the refusals that a held lock or a retained transaction
// causes, so that they lead to the one command that knows what works.
const lockStatusHint = "run `taskrail lock status` for the next step"

const stagedFilePrefix = ".taskrail-durable-"

// LockNextStep says how to get past the lock and the retained transaction that
// status observed. A lock names a transaction ID whether or not that transaction
// was ever retained, `lock clear` refuses while anything is retained, and
// `recover` refuses a transaction that it cannot finish, so only what is on disk
// decides which command to print (T-506). It writes nothing.
func (s *Service) LockNextStep(ctx context.Context, status LockStatusResult) (string, error) {
	// A live owner may still change the tree, so it is only read once that is
	// excluded.
	if status.Held {
		live, err := repolock.MayBeRunning(s.lockRepository(), *status.Owner)
		if err != nil {
			return "", err
		}
		if live {
			return s.inUseStep(*status.Owner), nil
		}
	}
	tree, err := s.observeLockRecovery()
	if err != nil {
		return "", err
	}
	if !status.Held {
		return s.unlockedNextStep(ctx, tree), nil
	}
	return ownerCaveat(*status.Owner) + s.abandonedNextStep(ctx, tree, *status.Owner, *status.SHA256), nil
}

// inUseStep covers a pid that is in use while nothing proves that the owner is
// gone. No command acts then, so a user who knows better needs a manual step
// (T-527).
func (s *Service) inUseStep(owner repolock.Owner) string {
	return fmt.Sprintf("in use: pid %d is in use on this host, and nothing proves that the owner is gone, so `lock clear` and `recover` refuse. Wait until it has finished, then run `taskrail lock status` again.\n"+
		"Only if you know that the owner is gone, because its pid was reused or it was killed and not collected yet:\n"+
		"%s"+
		"1. Make sure that no Taskrail process is running in any linked worktree, or in another container that uses this repository.\n"+
		"2. Move only the lock file %s to another place.\n"+
		"3. Run `taskrail lock status` again.",
		owner.PID, ownerCaveat(owner), repolock.LockPath(s.lockRepository()))
}

// ownerCaveat names what Taskrail cannot establish about a lock owner.
func ownerCaveat(owner repolock.Owner) string {
	caveat := ""
	if !owner.OnThisHost() {
		caveat = fmt.Sprintf("Taskrail cannot check processes on %s. Make sure there that pid %d has exited.\n", owner.Host, owner.PID)
	}
	if owner.Command == "loop" {
		caveat += "An agent that the loop started can outlive it. Stop it first.\n"
	}
	return caveat
}

func (s *Service) abandonedNextStep(ctx context.Context, tree durablefs.TreeSnapshot, owner repolock.Owner, digest string) string {
	clearStep := "clear (only when the owner is gone): " + lockClearCommand(owner.LockID, digest)
	transactions, others := retainedNames(tree)
	switch {
	case !recoveryRetained(tree):
		// `lock clear` refuses some repositories that `lock status` admits.
		if _, err := newService(s.paths.RepoRoot, false); err != nil {
			return fmt.Sprintf("unknown: `lock clear` refuses: %v\nNo transaction is retained. Fix this first, then %s", err, clearStep)
		}
		return "No transaction is retained, so there is nothing to recover.\n" + clearStep
	case owner.TransactionID != nil && slices.Contains(transactions, *owner.TransactionID):
		transactionID := *owner.TransactionID
		recoverStep := lockRecoverStep(owner, digest)
		err := s.previewRetained(ctx, transactionID, owner.Command)
		if err == nil {
			return recoverStep
		}
		if s.localStartGone(transactionID) {
			return s.localStartGoneStep(transactionID, clearStep+"\n4. "+localStartAgain)
		}
		// A repository that moved since still recovers here, so the recorded
		// root only explains a refusal.
		if !sameDirectory(owner.RepositoryRoot, s.paths.RepoRoot) {
			return s.otherWorktreeStep(transactionID, owner.RepositoryRoot, recoverStep, err)
		}
		return s.refusedRecovery(transactionID, err) +
			"1. Fix what this names, then " + recoverStep + "\n" +
			"2. If the lock is still held and nothing is retained, " + clearStep
	case len(transactions) == 0 && onlyStagedFiles(others):
		if owner.TransactionID != nil && s.previewRetained(ctx, *owner.TransactionID, owner.Command) == nil {
			return lockRecoverStep(owner, digest)
		}
		return s.stagedFilesStep(others) + "\n3. " + clearStep
	}
	return fmt.Sprintf("unknown: %s holds %s, which this lock does not name, so `recover` and `lock clear` refuse.\n"+
		"%s\n"+
		"1. Make sure that no Taskrail process is running in any linked worktree.\n"+
		"2. Move only the lock file %s to another place.\n"+
		"3. Run `taskrail lock status` again. It can then check what is retained on its own.",
		transactionsPath(s.paths), strings.Join(append(transactions, others...), ", "),
		s.keepTransactions(), repolock.LockPath(s.paths.LockRepository()))
}

// otherWorktreeStep covers a refused transaction whose lock recorded another
// root. Without a worktree of this repository at that root, nothing tells
// whether this is the same worktree in a new place.
func (s *Service) otherWorktreeStep(transactionID, root, recoverStep string, refusal error) string {
	if other, err := DiscoverRecoveryPaths(root); err == nil && other.RepoRoot == root && sameDirectory(other.GitCommonDir, s.paths.GitCommonDir) {
		return fmt.Sprintf("Transaction %s changed another worktree, which has to recover it: run `taskrail lock status` in %s.", transactionID, root)
	}
	return s.refusedRecovery(transactionID, refusal) +
		fmt.Sprintf("It was started in %s, where no worktree of this repository is found now.\n", root) +
		"- If this is that worktree in a new place, fix what the message names, then " + recoverStep + "\n" +
		"- If it is in another place, run `taskrail lock status` there, and do not change files here.\n" +
		"- If it was removed, no command can finish the transaction, and `lock clear` refuses while it is retained."
}

func sameDirectory(a, b string) bool {
	left, leftErr := os.Stat(a)
	right, rightErr := os.Stat(b)
	return leftErr == nil && rightErr == nil && os.SameFile(left, right)
}

func (s *Service) unlockedNextStep(ctx context.Context, tree durablefs.TreeSnapshot) string {
	const unlocked = "no repository mutation lock is held"
	transactions, others := retainedNames(tree)
	switch {
	case !recoveryRetained(tree):
		return unlocked
	case len(transactions) != 0:
		recoverStep := "recover: taskrail recover " + transactions[0]
		if err := s.previewRetained(ctx, transactions[0], ""); err != nil {
			if s.localStartGone(transactions[0]) {
				return unlocked + "\n" + s.localStartGoneStep(transactions[0], localStartAgain)
			}
			return unlocked + "\n" + s.refusedRecovery(transactions[0], err) +
				"1. Run `taskrail lock status` in the worktree where the command was interrupted. Only that worktree may accept it.\n" +
				"2. If it is refused there too, fix what the message names, then " + recoverStep
		}
		return unlocked + "\n" + recoverStep
	case onlyStagedFiles(others):
		return unlocked + "\n" + s.stagedFilesStep(others)
	}
	return fmt.Sprintf("%s\nunknown: %s holds %s, which names no transaction, so `recover` cannot act.\n%s\nFind out where these files come from before you move them.",
		unlocked, transactionsPath(s.paths), strings.Join(others, ", "), s.keepTransactions())
}

// previewRetained runs the checks of a `recover` preview without its lock, which
// a read-only command must not take.
func (s *Service) previewRetained(ctx context.Context, transactionID, ownerCommand string) error {
	if err := s.refuseRecoveryAfterReplacedMarker(); err != nil {
		return err
	}
	ownership := recoveryPreviewOwnership{repository: s.paths.LockRepository(), transactionID: transactionID}
	preview, err := s.runRecovery(ctx, ownership, transactionID, ownerCommand, false)
	if err != nil {
		return s.mapRecoveryError(transactionID, nil, err)
	}
	_, err = s.recoveryResult(preview, "none", nil)
	return err
}

func (s *Service) refusedRecovery(transactionID string, err error) string {
	return fmt.Sprintf("unknown: transaction %s is retained, but `recover` refuses it: %v\n%s\n", transactionID, err, s.keepTransactions())
}

// stagedFilesStep covers a kill while a marker of a transaction was staged, when
// the file does not prove that it belongs to the transaction that the lock names:
// an older build staged it, or its content changed (T-513). Only the preparing and
// the clearing marker are ever staged at the top level, and neither holds a byte of
// a user's file, so setting them aside loses nothing.
func (s *Service) stagedFilesStep(names []string) string {
	return fmt.Sprintf("unknown: %s holds only unfinished files that name no transaction, so `recover` and `lock clear` refuse: %s\n"+
		"1. Make sure that no Taskrail process is running in any linked worktree.\n"+
		"2. Move these files to another place, and keep them until `taskrail validate` passes.",
		transactionsPath(s.paths), strings.Join(names, ", "))
}

// localStartGone reports whether transactionID is an unfinished `init --local` of this
// worktree whose storage directories are missing. Builds before T-585 removed them after a
// failure, and `recover` refuses that. No plan can be here: only that command creates
// the origin record, and it runs only where no plan is.
func (s *Service) localStartGone(transactionID string) bool {
	return !exists(s.paths.ConfigFile) && durabletx.DirectoryGone(s.paths.LockRepository(), transactionID, durabletx.Worktree, localStorageRoot+"/runtime/origin.json")
}

const localStartAgain = "Run `taskrail init --local` again."

func (s *Service) localStartGoneStep(transactionID, thirdStep string) string {
	return fmt.Sprintf("unknown: transaction %s of an unfinished `taskrail init --local` is retained, but directories of %s that `recover` needs are gone. Older versions of Taskrail could remove them after a failure.\n"+
		"The transaction holds no plan, only a copy of the Git exclude file from before that command.\n"+
		"1. Make sure that no Taskrail process is running in any linked worktree.\n"+
		"2. Move only the entries of %s whose names start with %s to another place, and keep them until `taskrail validate` passes.\n"+
		"3. %s",
		transactionID, localStorageRoot, transactionsPath(s.paths), transactionID, thirdStep)
}

func (s *Service) keepTransactions() string {
	return fmt.Sprintf("Keep %s: it can hold the only copy of your files.", transactionsPath(s.paths))
}

func transactionsPath(paths Paths) string {
	base, relative := recoveryLocation(paths)
	return filepath.Join(base, filepath.FromSlash(relative))
}

func lockRecoverStep(owner repolock.Owner, digest string) string {
	return fmt.Sprintf("recover (only when the owner is gone): taskrail recover %s --take-over-lock %s --expect-sha256 %s", *owner.TransactionID, owner.LockID, digest)
}

func lockClearCommand(lockID, digest string) string {
	return fmt.Sprintf("taskrail lock clear %s --expect-sha256 %s", lockID, digest)
}

// retainedNames splits the top level of the transactions directory into the
// transaction IDs that its directories and markers name, and every other name.
func retainedNames(tree durablefs.TreeSnapshot) (transactions, others []string) {
	for _, entry := range tree.Entries {
		top, _, _ := strings.Cut(entry.Path, "/")
		if id, _, _ := strings.Cut(top, "."); transactionIDPattern.MatchString(id) {
			transactions = append(transactions, id)
		} else {
			others = append(others, top)
		}
	}
	slices.Sort(transactions)
	slices.Sort(others)
	return slices.Compact(transactions), slices.Compact(others)
}

func onlyStagedFiles(names []string) bool {
	return !slices.ContainsFunc(names, func(name string) bool { return !strings.HasPrefix(name, stagedFilePrefix) })
}
