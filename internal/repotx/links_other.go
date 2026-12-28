//go:build !windows

package repotx

import "path/filepath"

// EvalLinks is filepath.EvalSymlinks, which follows every link outside Windows.
func EvalLinks(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
