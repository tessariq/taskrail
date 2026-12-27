package taskrail

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"

	"github.com/tessariq/taskrail/internal/durablefs"
)

// LoopResultFile retains the canonical destination and the parent identity that
// must still name the same no-follow directory at final publication.
type LoopResultFile struct {
	path           string
	parent         string
	leaf           string
	parentIdentity durablefs.Identity
}

var testHookLoopResultBeforePublish func()
var testHookLoopResultAfterPublish func()

// PrepareLoopResultFile validates the caller-owned destination before repository
// preflight, so ordinary refusals can still produce an out-of-band envelope.
func PrepareLoopResultFile(path string) (*LoopResultFile, error) {
	if path == "" {
		return nil, invalidArgumentsf("--result-file requires a non-empty path")
	}
	abs, err := absoluteArgument(path)
	if err != nil {
		return nil, invalidArgumentsf("resolve --result-file: %v", err)
	}
	abs = filepath.Clean(abs)
	parent, leaf := filepath.Dir(abs), filepath.Base(abs)
	root, err := durablefs.OpenExternal(parent)
	if err != nil {
		return nil, WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("open result-file parent: %w", err))
	}
	defer root.Close()
	entry, err := root.Bind(leaf)
	if err == nil {
		entry.Close()
		return nil, WithMachineErrorCode(MachineCodeDestinationExists, fmt.Errorf("result file already exists: %s", abs))
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("inspect result file: %w", err))
	}
	return &LoopResultFile{path: abs, parent: parent, leaf: leaf, parentIdentity: root.Identity()}, nil
}

// ValidateLoopResultFile rejects destinations that would alter or alias
// repository inputs. It runs after discovery but before the loop's repository
// preflight.
func (s *Service) ValidateLoopResultFile(result *LoopResultFile) error {
	roots := slices.DeleteFunc([]string{
		s.paths.WorktreeRoot, s.paths.GitDir, s.paths.GitCommonDir, s.paths.ManagedRoot,
		s.paths.SpecsDir, s.paths.PlanningDir, s.paths.PromptsDir,
	}, func(root string) bool { return root == "" })
	return result.refuseWithin(roots)
}

// ValidateOutsideUndiscovered is the ValidateLoopResultFile of an invocation
// whose repository discovery from start failed. A repository it cannot locate
// for certain could hold any destination, so it refuses then too (T-463).
func (r *LoopResultFile) ValidateOutsideUndiscovered(start string) error {
	roots, err := locateRepositoryRoots(start)
	if err != nil {
		return WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("cannot tell whether result file %s is outside the repository: %w", r.path, err))
	}
	return r.refuseWithin(roots)
}

func (r *LoopResultFile) refuseWithin(roots []string) error {
	inside, err := durablefs.DirectoryWithinAny(r.parent, roots)
	if err != nil {
		return WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("compare result-file parent with repository inputs: %w", err))
	}
	if inside {
		return WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("result file must be outside repository inputs: %s", r.path))
	}
	return nil
}

// Publish reopens the original parent without following substitutions and uses a
// no-clobber final link, leaving a late target or swapped parent unclaimed.
func (r *LoopResultFile) Publish(document []byte) error {
	if testHookLoopResultBeforePublish != nil {
		testHookLoopResultBeforePublish()
	}
	root, err := durablefs.OpenExternal(r.parent)
	if err != nil {
		return err
	}
	defer root.Close()
	if root.Identity() != r.parentIdentity {
		return fmt.Errorf("%w: result-file parent changed", durablefs.ErrConflict)
	}
	entry, err := root.Bind(r.leaf)
	if err == nil {
		entry.Close()
		return fs.ErrExist
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	_, err = root.Publish(r.leaf, append(document, '\n'), 0o600)
	if !loopResultPublicationCommitted(err, r.leaf) {
		return err
	}
	if testHookLoopResultAfterPublish != nil {
		testHookLoopResultAfterPublish()
	}
	current, err := durablefs.OpenExternal(r.parent)
	if err != nil {
		return err
	}
	defer current.Close()
	if current.Identity() != r.parentIdentity {
		return fmt.Errorf("%w: result-file parent changed after publication", durablefs.ErrConflict)
	}
	return nil
}

func loopResultPublicationCommitted(err error, expectedPath string) bool {
	if err == nil {
		return true
	}
	var mutation *durablefs.MutationError
	return errors.As(err, &mutation) && mutation.Operation == "publish" &&
		mutation.Path == expectedPath && mutation.Committed && errors.Is(err, durablefs.ErrUnsupported)
}
