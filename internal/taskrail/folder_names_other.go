//go:build !windows

package taskrail

import (
	"os"
	"path/filepath"
	"strings"
)

// resolveNames follows symlinks and then takes each name as its directory lists
// it. macOS and some Linux mounts also accept other spellings, which
// EvalSymlinks keeps.
func resolveNames(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || !filepath.IsAbs(resolved) {
		return resolved, err
	}
	current := string(filepath.Separator)
	for name := range strings.SplitSeq(resolved, current) {
		if name != "" {
			current = filepath.Join(current, listedName(current, name))
		}
	}
	return current, nil
}

// listedName compares directories, not spellings: only the filesystem knows which
// names it takes for equal, and repo and Repo can be two folders. It returns name
// itself if parent does not list the directory or may not be read.
func listedName(parent, name string) string {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return name
	}
	for _, entry := range entries {
		if entry.Name() == name {
			return name
		}
	}
	directory, err := os.Lstat(filepath.Join(parent, name))
	if err != nil {
		return name
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if info, err := entry.Info(); err == nil && os.SameFile(info, directory) {
			return entry.Name()
		}
	}
	return name
}
