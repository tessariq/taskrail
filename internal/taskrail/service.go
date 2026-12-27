package taskrail

import "time"

type Service struct {
	paths          Paths
	now            func() time.Time
	completionID   func() (string, error)
	verificationID func() (string, error)
	recovery       recoveryAdmission
}

func NewService(start string) (*Service, error) {
	return newService(start, true)
}

// newService can name the steps for a mixed state although a lock is held, for
// `lock status`, to which the refusal otherwise sends the user first.
func newService(start string, lockFirst bool) (*Service, error) {
	paths, err := DiscoverPaths(start)
	if err != nil {
		err = explainMixedState(err, lockFirst)
		// A fenced migration marker with retained transaction state is an
		// interrupted migration: the repository-wide recovery fence names the
		// exact next action, so it outranks the marker's own refusal.
		if MachineFailureFor(err).Code != MachineCodeMigrationInProgress {
			return nil, err
		}
		fenced, fenceErr := DiscoverRecoveryPaths(start)
		if fenceErr != nil {
			return nil, err
		}
		snapshot, snapshotErr := observeRecovery(fenced)
		if snapshotErr != nil || !recoveryRetained(snapshot) {
			return nil, err
		}
		return nil, recoveryPending(fenced, snapshot)
	}
	recovery, err := inspectRecovery(paths)
	if err != nil {
		return nil, err
	}
	return &Service{paths: paths, now: time.Now, completionID: randomCompletionID, verificationID: randomVerificationID, recovery: recovery}, nil
}

// CheckRecovery closes the admission boundary around one semantic operation:
// when it fails, retained transaction state exists now and the caller must
// discard any result. The boundary refuses on the observed state rather than on
// a diff against construction time, because a command that itself publishes and
// clears one durable transaction legitimately changes the tree (including
// leaving an empty transactions directory, which is not retained state).
func (s *Service) CheckRecovery() error {
	_, err := inspectRecovery(s.paths)
	return err
}

// BootstrapLocalIfUninitialized creates the ignored local layout only when the
// caller has already selected a writer eligible for implicit bootstrap. It returns
// the warning that reports the new layout, or none when a layout was there.
func (s *Service) BootstrapLocalIfUninitialized() ([]Warning, error) {
	_, found, err := readMarker(s.paths.RepoRoot)
	if err != nil || found {
		return nil, err
	}
	message, outer := "local storage was initialized", s.outerPlanRoot()
	if outer != "" {
		message += " in " + s.paths.RepoRoot
	}
	// The user did not ask for a new plan here, so a deleted one must not go unnoticed.
	if exclude, err := s.planLocalExclude(); err == nil && exclude.leftover() {
		message += " with a new, empty plan; " + leftoverPlan(exclude.path)
	}
	if outer != "" {
		message += "; the plan in " + outer + " is not used in " + s.paths.RepoRoot
	}
	if _, err := s.Init(InitInput{Local: true}); err != nil {
		return nil, err
	}
	return []Warning{{Code: "local_initialized", Message: message, StorageMode: string(StorageLocal), StorageRoot: localStorageRoot}}, nil
}
