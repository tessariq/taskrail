package repotx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// EvalLinks is filepath.EvalSymlinks that also follows junctions, where EvalSymlinks
// stops: it returns the junction itself, and an error for a path behind it. It asks
// Windows only then, because Windows would also replace a mapped drive with its network
// share, where cmd.exe cannot work.
func EvalLinks(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		if info, err := os.Lstat(resolved); err == nil && (info.IsDir() || info.Mode().IsRegular()) {
			return resolved, nil
		}
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	length, err := windows.GetFinalPathNameByHandle(windows.Handle(file.Fd()), &buffer[0], uint32(len(buffer)), 0)
	if err != nil {
		// Not wrapped: Windows reports a volume without a name as a missing path, but
		// this one exists, and a caller must not take it for absent.
		return "", fmt.Errorf("resolve %s: %v", path, err)
	}
	if int(length) >= len(buffer) {
		return "", fmt.Errorf("resolve %s: the path is too long", path)
	}
	final := windows.UTF16ToString(buffer)
	if share, found := strings.CutPrefix(final, `\\?\UNC\`); found {
		return `\\` + share, nil
	}
	return strings.TrimPrefix(final, `\\?\`), nil
}
