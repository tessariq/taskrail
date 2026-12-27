package taskrail

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ResolveDirectory returns the one path that every name of a directory leads to,
// so that a repository has the same identity, and the same lock, however it was
// entered: through a symlink (T-557), in another letter case or Unicode form, or
// through a Windows junction or short name (T-576). A Windows drive letter made by
// subst or for a network share keeps its own path, unless a junction follows.
func ResolveDirectory(path string) (string, error) {
	resolved, err := resolveNames(path)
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

// physicalFile follows the links on the way to a file. EvalSymlinks alone fails
// behind a Windows junction.
func physicalFile(path string) (string, error) {
	dir, name := filepath.Split(path) // It keeps "..", which names another directory after a link.
	dir, err := ResolveDirectory(dir)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(filepath.Join(dir, name))
}

// absoluteArgument resolves a relative path argument as the shell does. Leading
// ".." leave the working directory by the name the user entered, which matters on
// Windows, and the links on the way there are then resolved, because the argument
// does not name them. Links that it does name stay for the caller to refuse.
func absoluteArgument(path string) (string, error) {
	abs, err := filepath.Abs(path)
	rest := filepath.Clean(path)
	if err != nil || filepath.IsAbs(rest) || os.IsPathSeparator(rest[0]) {
		return abs, err
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	up := ".." + string(filepath.Separator)
	for rest += string(filepath.Separator); strings.HasPrefix(rest, up); rest = rest[len(up):] {
		dir = filepath.Dir(dir)
	}
	// Windows also changes names, such as one that ends in a dot, and NUL is in no directory.
	rest, err = filepath.Rel(dir, abs)
	if err != nil || !filepath.IsLocal(rest) {
		return abs, nil
	}
	return filepath.Join(physicalPath(dir), rest), nil
}
