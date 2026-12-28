package durabletx

import (
	"errors"
	"io/fs"
	"path"
	"slices"

	"github.com/tessariq/taskrail/internal/durablefs"
)

// sweepStaged removes the temporary files that killed or failed publications of the
// transaction left, or only checks them without apply. It covers every directory
// that the transaction publishes into. It has to run before the fence clears,
// because afterwards nothing leads back to these files (T-513).
func sweepStaged(store *store, id string, entries []*transactionEntry, apply bool) error {
	tx := store.transactionDir(id)
	type directory struct {
		root      *durablefs.Root
		path      string
		published []string
	}
	// Every name in the transaction's own directories is one of its files.
	directories := []directory{
		{store.base, store.transactions, nil}, {store.base, tx, nil},
		{store.base, tx + "/" + originalsDirName, nil}, {store.base, tx + "/" + finalsDirName, nil},
	}
	for _, entry := range entries {
		if !entry.manifest.Published {
			continue
		}
		root, parent := store.rootFor(entry.manifest.Kind), path.Dir(entry.manifest.Path)
		at := slices.IndexFunc(directories, func(dir directory) bool { return dir.root == root && dir.path == parent })
		if at < 0 {
			at = len(directories)
			directories = append(directories, directory{root: root, path: parent})
		}
		directories[at].published = append(directories[at].published, path.Base(entry.manifest.Path))
	}
	for _, dir := range directories {
		if _, err := dir.root.SweepStaged(dir.path, dir.published, apply); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// recoverUnrecorded finishes a transaction that was killed while its first record
// was still a temporary file. Nothing was published then, so removing that file is
// the whole recovery. The action stays empty when there is no such file.
func recoverUnrecorded(store *store, req RecoveryRequest) (RecoveryResult, error) {
	recorded, err := durablefs.DirectoryPresent(store.baseAbsolute, store.transactionDir(req.TransactionID))
	if err != nil || recorded || req.OwnerCommand == "" {
		return RecoveryResult{}, err
	}
	found, err := store.base.SweepStaged(store.transactions, nil, req.Apply)
	if errors.Is(err, fs.ErrNotExist) || err == nil && found == 0 {
		return RecoveryResult{}, nil
	}
	if err != nil {
		return RecoveryResult{}, failure(KindConflict, req.TransactionID, PhasePrepared, nil, err)
	}
	if req.Apply {
		// An empty directory retains nothing, so this may fail.
		_ = removeDirectory(store.base, store.transactions)
	}
	return RecoveryResult{TransactionID: req.TransactionID, Command: req.OwnerCommand, Phase: PhasePrepared,
		Action: ClearFence, Applied: req.Apply}, nil
}
