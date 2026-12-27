package taskrail

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// resolveNames asks Windows only where EvalSymlinks, which already corrects letter
// case and short names, does not reach a plain directory: it stops at a junction.
// Windows would also replace a mapped drive with its network share, where cmd.exe
// cannot work.
func resolveNames(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		if info, err := os.Lstat(resolved); err == nil && info.IsDir() {
			return resolved, nil
		}
	}
	directory, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer directory.Close()
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	length, err := windows.GetFinalPathNameByHandle(windows.Handle(directory.Fd()), &buffer[0], uint32(len(buffer)), 0)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", path, err)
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
