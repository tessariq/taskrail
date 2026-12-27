package taskrail

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// locateRepositoryRoots lists the worktree, Git directories, and managed root
// around start for a caller that must stay outside a repository DiscoverPaths
// refused (T-463). It never reads the Taskrail configuration and accepts the
// symlinks and name aliases discovery refuses. No roots means no repository; an
// error means one may exist whose extent is unknown.
func locateRepositoryRoots(start string) ([]string, error) {
	abs, err := filepath.Abs(start)
	if err != nil {
		return nil, fmt.Errorf("resolve path: %w", err)
	}
	resolved, err := resolveDirectory(abs)
	if err != nil {
		return nil, err
	}
	managed, err := locateManagedRoots(resolved)
	if err != nil {
		return nil, err
	}
	roots := managed
	// The nearest Git repository may be nested in the managed one, which then
	// has Git directories of its own.
	for _, dir := range append([]string{resolved}, managed...) {
		git, err := locateGitRoots(dir)
		if err != nil {
			return nil, err
		}
		roots = append(roots, git...)
	}
	return roots, nil
}

// physicalPath resolves the symlinks of path, so that a repository has one
// identity however it was entered (T-557). It leaves a path it cannot resolve to
// the caller's own check, which names the cause.
func physicalPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}

func readGitDirPointer(worktree, entry string) (string, error) {
	data, err := os.ReadFile(entry)
	if err != nil {
		return "", fmt.Errorf("read Git directory marker: %w", fsCause(err))
	}
	line := strings.TrimSpace(string(data))
	if !strings.HasPrefix(line, "gitdir: ") || strings.Contains(line, "\n") {
		return "", fmt.Errorf("Git directory marker is malformed")
	}
	dir := strings.TrimPrefix(line, "gitdir: ")
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(worktree, dir)
	}
	if pathWithinRepository(worktree, dir) {
		return filepath.Clean(dir), nil // A link inside the worktree stays for the caller to refuse.
	}
	return physicalGitPointer(dir), nil
}

// physicalGitPointer resolves only the symlinks above the Git directory that a
// .git file names, as after a repository was moved and a link left in its place
// (T-557). A link at a .git directory or a bare repository with linked worktrees, or
// inside either, stays for the caller to refuse.
func physicalGitPointer(path string) string {
	path = filepath.Clean(path)
	gitDir := path
	if filepath.Base(filepath.Dir(path)) == "worktrees" {
		gitDir = filepath.Dir(filepath.Dir(path))
	}
	for dir := path; filepath.Dir(dir) != dir; dir = filepath.Dir(dir) {
		if filepath.Base(dir) == ".git" {
			gitDir = dir // It also holds the directories of submodules.
		}
	}
	parent := filepath.Dir(gitDir)
	return filepath.Join(physicalPath(parent), strings.TrimPrefix(path, parent))
}

// locateGitRoots climbs past an alias of .git, which Git itself ignores on a
// case-sensitive filesystem.
func locateGitRoots(start string) ([]string, error) {
	var roots []string
	for current := start; ; current = filepath.Dir(current) {
		entries, err := portableEntries(current, ".git")
		if err != nil {
			return nil, err
		}
		if len(entries) == 0 && isGitDirectory(current) && !samePortableName(filepath.Base(current), ".git") {
			return nil, fmt.Errorf("%s is a Git directory whose worktree is unknown", current)
		}
		for _, entry := range entries {
			worktree, err := locateWorktreeRoots(current, entry)
			if err != nil {
				return nil, err
			}
			roots = append(roots, worktree...)
		}
		if slices.Contains(entries, filepath.Join(current, ".git")) || filepath.Dir(current) == current {
			return roots, nil
		}
	}
}

// locateWorktreeRoots resolves symlinks before each relative Git pointer,
// because the pointer is relative to the real directory.
func locateWorktreeRoots(worktree, entry string) ([]string, error) {
	worktree, err := resolveDirectory(worktree)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(entry)
	if err != nil {
		return nil, fmt.Errorf("inspect Git directory: %w", err)
	}
	gitDir := entry
	if !info.IsDir() {
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("Git directory marker %s is not a regular file or directory", entry)
		}
		if gitDir, err = readGitDirPointer(worktree, entry); err != nil {
			return nil, err
		}
	}
	if gitDir, err = resolveDirectory(gitDir); err != nil {
		return nil, err
	}
	common, err := readGitCommonDir(gitDir)
	if err != nil {
		return nil, err
	}
	if common, err = resolveDirectory(common); err != nil {
		return nil, err
	}
	if !isGitDirectory(common) {
		return nil, fmt.Errorf("%s is not a Git directory", common)
	}
	return []string{worktree, gitDir, common}, nil
}

// locateManagedRoots returns the nearest directory with an intact layout marker,
// and any below it whose damaged or alias marker stopped discovery earlier.
func locateManagedRoots(start string) ([]string, error) {
	var roots []string
	for current := start; ; current = filepath.Dir(current) {
		marked, intact, err := inspectLayoutMarker(current)
		if err != nil {
			return nil, err
		}
		if marked {
			root, err := resolveDirectory(current)
			if err != nil {
				return nil, err
			}
			roots = append(roots, root)
		}
		if intact || filepath.Dir(current) == current {
			return roots, nil
		}
	}
}

func inspectLayoutMarker(dir string) (marked, intact bool, err error) {
	entries, err := portableEntries(dir, taskrailConfigDir)
	if err != nil {
		return false, false, err
	}
	for _, entry := range entries {
		if info, err := os.Stat(entry); err != nil || !info.IsDir() {
			marked = true
			continue
		}
		markers, err := portableEntries(entry, taskrailConfigFile)
		if err != nil {
			return false, false, err
		}
		marked = marked || len(markers) != 0
		// Only the listed spelling tells an alias apart where Lstat ignores case.
		if slices.Contains(markers, markerPath(dir)) {
			parent, parentErr := os.Lstat(entry)
			marker, markerErr := os.Lstat(markerPath(dir))
			intact = parentErr == nil && parent.IsDir() && markerErr == nil && marker.Mode().IsRegular()
		}
	}
	return marked, intact, nil
}

// resolveDirectory refuses what EvalSymlinks leaves unresolved, such as a
// Windows junction, because the directories above it are then unknown.
func resolveDirectory(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("resolve directory: %w", err)
	}
	info, err := os.Lstat(resolved)
	if err != nil {
		return "", fmt.Errorf("resolve directory: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s does not resolve to a plain directory", path)
	}
	return resolved, nil
}

// isGitDirectory looks for the entries Git requires of a repository directory.
func isGitDirectory(dir string) bool {
	return exists(filepath.Join(dir, "HEAD")) && exists(filepath.Join(dir, "objects")) && exists(filepath.Join(dir, "refs"))
}

// portableEntries finds wanted in parent under every spelling discovery would
// refuse as an alias. Where parent may be searched but not listed, only the
// exact name can be checked.
func portableEntries(parent, wanted string) ([]string, error) {
	listed, err := os.ReadDir(parent)
	if errors.Is(err, fs.ErrPermission) {
		exact := filepath.Join(parent, wanted)
		_, err = os.Lstat(exact)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return []string{exact}, nil
	}
	if err != nil {
		return nil, err
	}
	var found []string
	for _, entry := range listed {
		if samePortableName(entry.Name(), wanted) {
			found = append(found, filepath.Join(parent, entry.Name()))
		}
	}
	return found, nil
}
