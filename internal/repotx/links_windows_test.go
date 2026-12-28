package repotx

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A junction decides by where it leads, also from a drive letter made by subst, which the
// resolved path does not have.
func TestInspectFollowsJunctions(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) error {
		output, err := exec.Command("cmd", append([]string{"/c"}, args...)...).CombinedOutput()
		if err != nil {
			t.Logf("%v: %v\n%s", args, err, output)
		}
		return err
	}
	repo := filepath.Join(base, "repo")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		"in":  filepath.Join(repo, "real"),
		"out": filepath.Join(base, "outside"),
	} {
		if err := os.MkdirAll(target, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(target, "old.md"), []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := run("mklink", "/J", filepath.Join(repo, link), target); err != nil {
			t.Fatal(err)
		}
	}
	roots := []string{repo}
	for letter := 'Z'; letter > 'F'; letter-- {
		drive := string(letter) + ":"
		if _, err := os.Stat(drive + `\`); err == nil || run("subst", drive, base) != nil {
			continue
		}
		t.Cleanup(func() { _ = run("subst", drive, "/D") })
		roots = append(roots, filepath.Join(drive+`\`, "repo"))
		break
	}
	if len(roots) == 1 {
		t.Error("no free drive letter for subst")
	}

	for _, root := range roots {
		for _, name := range []string{"old.md", "new.md", "new/deep.md"} {
			inspect := func(link string) error {
				reported := link + "/" + name
				return Inspect(root, Path{Kind: Managed, Reported: reported, Physical: filepath.Join(root, link, filepath.FromSlash(name))})
			}
			if err := inspect("in"); err != nil {
				t.Errorf("%s inside, from %s: %v", name, root, err)
			}
			var refusal *Error
			if err := inspect("out"); !errors.As(err, &refusal) || refusal.Kind != KindOutsideRepository {
				t.Errorf("%s outside, from %s: %v", name, root, err)
			}
		}
	}
}
