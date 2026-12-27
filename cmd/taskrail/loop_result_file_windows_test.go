package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// T-576: Windows drops ".." before it follows a junction. The junctions that the
// user entered do not make a relative destination unsafe.
func TestRelativeResultFileThroughAJunction(t *testing.T) {
	repo := setupUninitializedGitRepo(t)
	base := t.TempDir()
	above, root := filepath.Join(base, "above"), filepath.Join(base, "root")
	for link, target := range map[string]string{above: filepath.Dir(repo), root: repo} {
		if output, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Fatalf("mklink: %v\n%s", err, output)
		}
	}
	through := filepath.Join(above, filepath.Base(repo))
	for _, test := range []struct{ start, destination, want, lands string }{
		{through, `..\above.json`, "--timeout must be a positive Go duration", filepath.Join(filepath.Dir(repo), "above.json")},
		{through, `..\dot.json.`, "--timeout must be a positive Go duration", filepath.Join(filepath.Dir(repo), "dot.json")},
		{root, `..\root.json`, "--timeout must be a positive Go duration", filepath.Join(base, "root.json")},
		{through, "inside.json", "must be outside repository inputs", ""},
		{root, "inside.json", "must be outside repository inputs", ""},
		{through, `..\..\above\again.json`, "is a symbolic link or other reparse point", ""},
		{base, `above\named.json`, "is a symbolic link or other reparse point", ""},
	} {
		// The variable makes TestMain run the real main.
		command := exec.Command(os.Args[0], "loop", "--result-file", test.destination, "--timeout", "0s", "--", "not-run")
		command.Dir, command.Env = test.start, append(os.Environ(), "LOOP_TEST_REJECT=unused")
		if output, err := command.CombinedOutput(); err == nil || !strings.Contains(string(output), test.want) ||
			strings.Contains(string(output), "publish result file") {
			t.Errorf("%s from %s: %v\n%s", test.destination, test.start, err, output)
		}
		if test.lands == "" {
			continue
		}
		if _, err := os.Stat(test.lands); err != nil {
			t.Errorf("%s from %s: %v", test.destination, test.start, err)
		}
	}
}
