package taskrail

import "github.com/tessariq/taskrail/internal/repotx"

// resolveNames needs no more than the links: Windows and EvalSymlinks already correct
// letter case and short names.
func resolveNames(path string) (string, error) {
	return repotx.EvalLinks(path)
}
