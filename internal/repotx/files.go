package repotx

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// testHookAfterNoClobberLink simulates staging cleanup failures after the
// destination link has succeeded. It is nil outside tests.
var testHookAfterNoClobberLink func(string)

// This file is the transaction's filesystem half: how one path is read, proven
// to be inside the repository it claims, and replaced atomically. Everything
// here is deliberately plain — the normal transaction promises nothing about
// abrupt death, so there is no journal, no fsync of parent directories, and no
// cleverness beyond stage-then-rename.

// fsCause unwraps a filesystem error to its underlying cause so a reported
// message names the path the caller already spelled rather than the absolute
// physical location a *fs.PathError or *os.LinkError carries. Classification
// through errors.Is and errors.As is unaffected.
func fsCause(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	var linkErr *os.LinkError
	if errors.As(err, &linkErr) {
		return linkErr.Err
	}
	return err
}

// resolveRoot is the repository root with every symlink resolved. Publication
// compares real directories against it, so a symlinked component cannot make a
// path that passed the lexical containment check land somewhere else.
func resolveRoot(root string) (string, error) {
	resolved, err := EvalLinks(root)
	if err != nil {
		return "", failure(KindOutsideRepository, nil,
			fmt.Errorf("resolve repository root %s: %w", root, err))
	}
	return resolved, nil
}

func inside(root, path string) bool {
	relative, err := filepath.Rel(root, filepath.Clean(path))
	if err != nil {
		return false
	}
	return relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

// contains reports whether a path without links is in root. The names decide it unless
// the drives differ on Windows: a path behind a junction starts with the drive of its
// volume, while root keeps a drive letter made by subst or for a network share.
func contains(root, resolved string) bool {
	if strings.EqualFold(filepath.VolumeName(root), filepath.VolumeName(resolved)) {
		return inside(root, resolved)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		return false
	}
	for current := resolved; ; current = filepath.Dir(current) {
		if info, err := os.Stat(current); err == nil && os.SameFile(info, rootInfo) {
			return true
		}
		if filepath.Dir(current) == current {
			return false
		}
	}
}

// publishTo creates the candidate's parent directory and then proves the real
// directory — every symlink resolved — is still inside the locked repository.
// The lexical containment check at authorization cannot see a symlinked
// component, so without this a planted link would publish outside the
// repository. Git metadata is exempt for the same reason it is exempt there.
// Errors name the reported path, never the caller's absolute repository
// location, so a failure stays portable across machines (the T-088 contract).
func publishTo(root string, p Path, content []byte, mode fs.FileMode, noClobber bool) error {
	directory := filepath.Dir(p.Physical)
	// Prove containment before creating anything: a planted link partway down the
	// path would otherwise have directories made through it, outside the
	// repository, before any check could refuse the write.
	if err := proveContained(root, p, directory); err != nil {
		return err
	}
	if testHookBeforeMkdir != nil {
		testHookBeforeMkdir(p)
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", p.Reported, fsCause(err))
	}
	// Prove it again, now that the directory itself resolves: the first check
	// could only see its nearest existing ancestor, so a link planted at the leaf
	// while the directories were being created is only visible here. It narrows
	// the race rather than closing it — the stage-and-rename that follows has a
	// window of its own, which a normal transaction does not promise to cover.
	if err := proveContained(root, p, directory); err != nil {
		return err
	}
	return writeFile(p.Reported, p.Physical, content, mode, noClobber)
}

// proveContained refuses a directory that really lives outside the repository,
// following every symlink. The lexical containment check at authorization cannot
// see a symlinked component. Git metadata is exempt for the same reason it is
// exempt there: its canonical location is legitimately outside a worktree.
func proveContained(root string, p Path, directory string) error {
	if p.Kind == Git {
		return nil
	}
	resolved, err := existingAncestor(p.Reported, directory)
	if err != nil {
		return err
	}
	if !contains(root, resolved) {
		return failure(KindOutsideRepository, nil, fmt.Errorf(
			"%s path %q resolves through %s, outside repository %s",
			p.Kind, p.Reported, resolved, root))
	}
	return nil
}

// existingAncestor is the nearest ancestor of path that exists, with every
// symlink resolved. Resolving what is already there is the only way to judge a
// directory that has not been created yet.
func existingAncestor(reported, path string) (string, error) {
	for current := path; ; {
		resolved, err := EvalLinks(current)
		if err == nil {
			return resolved, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", failure(KindUnreadable, nil,
				fmt.Errorf("resolve directory of %s: %w", reported, fsCause(err)))
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", failure(KindUnreadable, nil,
				fmt.Errorf("resolve directory of %s: no ancestor of it exists", reported))
		}
		current = parent
	}
}

// resolvePath resolves every existing component and preserves any nonexistent
// suffix, giving authorization and publication the same physical spelling.
func resolvePath(reported, path string) (string, error) {
	clean := filepath.Clean(path)
	for current := clean; ; current = filepath.Dir(current) {
		resolved, err := EvalLinks(current)
		if err == nil {
			suffix, relErr := filepath.Rel(current, clean)
			if relErr != nil {
				return "", failure(KindUnreadable, nil,
					fmt.Errorf("resolve path %s: %w", reported, relErr))
			}
			return filepath.Join(resolved, suffix), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", failure(KindUnreadable, nil,
				fmt.Errorf("resolve path %s: %w", reported, fsCause(err)))
		}
		if filepath.Dir(current) == current {
			return "", failure(KindUnreadable, nil,
				fmt.Errorf("resolve path %s: no ancestor of it exists", reported))
		}
	}
}

// withEvidence attaches the per-path observations collected so far to a failure
// raised mid-scan, so a transaction that stopped on one unusable path still
// reports what it saw of the others.
func withEvidence(err error, entries []*entry) error {
	var txErr *Error
	if errors.As(err, &txErr) && txErr.snapshots == nil {
		txErr.snapshots = evidence(entries)
	}
	return err
}

// readState reads one path as the transaction is allowed to see it. An absent
// path is a legitimate state and reads as nil; a symlink or directory is not,
// because publishing through either would write somewhere other than the path
// the snapshot names.
func readState(path Path) (*fileState, error) {
	info, err := lstatRegular(path)
	if info == nil || err != nil {
		return nil, err
	}
	content, err := os.ReadFile(path.Physical)
	if err != nil {
		return nil, failure(KindUnreadable, nil, fmt.Errorf("snapshot %s: %w", path.Reported, fsCause(err)))
	}
	return &fileState{content: content, mode: info.Mode().Perm(), digest: digestOf(content)}, nil
}

// Inspect returns the error with which a transaction refuses what is at path, so that a
// caller can report it earlier. root must have its links resolved.
func Inspect(root string, path Path) error {
	if err := containedPath(root, path); err != nil {
		return err
	}
	_, err := lstatRegular(path)
	return err
}

// lstatRegular returns nil for an absent path.
func lstatRegular(path Path) (fs.FileInfo, error) {
	info, err := os.Lstat(path.Physical)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, failure(KindUnreadable, nil, fmt.Errorf("snapshot %s: %w", path.Reported, fsCause(err)))
	}
	if !info.Mode().IsRegular() {
		return nil, failure(KindNotRegularFile, nil,
			fmt.Errorf("%s path %q is not a regular file", path.Kind, path.Reported))
	}
	return info, nil
}

// observe re-reads one path and records what it found. A read that failed leaves
// no current digest at all: "I could not read this" and "these exact bytes are
// there" are different claims, and keeping the previous phase's digest would
// publish the second while meaning the first.
func observe(e *entry) (*fileState, error) {
	state, err := readState(e.path)
	if err != nil {
		e.current = nil
		return nil, err
	}
	e.current = digestPointer(state)
	return state, nil
}

// sameState compares exactly what the machine contract reports: presence and
// content digest. Mode is deliberately not part of it — a snapshot carries no
// mode, so a mode-only difference could be neither reported as a conflict nor
// explained by the evidence, and rollback's own compare has always been
// digest-only.
func sameState(a, b *fileState) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.digest == b.digest
}

// writeFile replaces a path atomically: the bytes are complete and flushed in a
// private sibling before the rename makes them visible, so a reader sees either
// the whole previous file or the whole new one; publishNew has one exception.
// reported is the portable spelling every error names; the staged sibling's own
// name is an implementation detail the caller never needs.
func writeFile(reported, physical string, content []byte, mode fs.FileMode, noClobber bool) error {
	directory := filepath.Dir(physical)
	file, err := os.CreateTemp(directory, "."+filepath.Base(physical)+".repotx-*")
	if err != nil {
		return fmt.Errorf("stage %s: %w", reported, fsCause(err))
	}
	staged := file.Name()
	removeStaged := func() error { return fsCause(os.Remove(staged)) }
	if err := stage(file, content, mode); err != nil {
		return errors.Join(err, removeStaged())
	}
	if noClobber {
		if err := publishNew(staged, physical); err != nil {
			return errors.Join(fmt.Errorf("publish %s: %w", reported, err), removeStaged())
		}
		if testHookAfterNoClobberLink != nil {
			testHookAfterNoClobberLink(staged)
		}
		// The destination is already published. A best-effort cleanup failure
		// leaves at most a private staged hard link, not semantic state, and must
		// not make Commit attempt rollback before marking publication.
		_ = removeStaged()
		return nil
	}
	if err := os.Rename(staged, physical); err != nil {
		return errors.Join(fmt.Errorf("publish %s: %w", reported, fsCause(err)), removeStaged())
	}
	return nil
}

// linkFile is os.Link outside tests, which simulate a filesystem without hard links.
var linkFile = os.Link

// publishNew gives a staged file its final name only while nothing has that name.
// A link failure other than "already exists" can mean a filesystem without hard
// links, such as exFAT. The name is then claimed exclusively and the staged file
// renamed over that claim, so a file that exists before the claim still wins.
// Between the two steps the file is empty: a kill leaves it so, and bytes that
// another process writes into it are lost.
func publishNew(staged, physical string) error {
	linkErr := fsCause(linkFile(staged, physical))
	if linkErr == nil || errors.Is(linkErr, fs.ErrExist) {
		return linkErr
	}
	claim, err := os.OpenFile(physical, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return errors.Join(linkErr, fsCause(err))
	}
	if err := errors.Join(fsCause(claim.Close()), fsCause(os.Rename(staged, physical))); err != nil {
		if removeErr := os.Remove(physical); removeErr != nil {
			err = errors.Join(err, fmt.Errorf("remove the empty file left there: %w", fsCause(removeErr)))
		}
		return errors.Join(linkErr, err)
	}
	return nil
}

func stage(file *os.File, content []byte, mode fs.FileMode) error {
	if _, err := file.Write(content); err != nil {
		file.Close()
		return fmt.Errorf("stage bytes: %w", fsCause(err))
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return fmt.Errorf("sync staged bytes: %w", fsCause(err))
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close staged bytes: %w", fsCause(err))
	}
	if err := os.Chmod(file.Name(), mode); err != nil {
		return fmt.Errorf("stage mode: %w", fsCause(err))
	}
	return nil
}
