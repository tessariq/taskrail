package durablefs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDirectoryWithinAnyComparesIdentity(t *testing.T) {
	parent := t.TempDir()
	repo := filepath.Join(parent, "repo")
	sibling := filepath.Join(parent, "repo-results")
	for _, dir := range []string{filepath.Join(repo, "docs", "out"), sibling} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		name    string
		dir     string
		variant bool
		want    bool
	}{
		{name: "base", dir: repo, want: true},
		{name: "nested", dir: filepath.Join(repo, "docs", "out"), want: true},
		{name: "parent of base", dir: parent},
		{name: "sibling sharing the name prefix", dir: sibling},
		{name: "case variant", dir: filepath.Join(parent, "REPO", "docs"), variant: true, want: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := os.Stat(test.dir); test.variant && errors.Is(err, fs.ErrNotExist) {
				t.Skip("case-sensitive filesystem has no case-variant alias")
			}
			got, err := DirectoryWithinAny(test.dir, []string{filepath.Join(parent, "missing"), repo})
			if err != nil || got != test.want {
				t.Fatalf("DirectoryWithinAny(%s) = %v, %v; want %v", test.dir, got, err, test.want)
			}
		})
	}
}

// A symlink stands in for a bind mount, which needs privileges to create: the
// directory is inside repo, but none of its named ancestors is.
func TestDirectoryWithinAnySearchesForSecondRoute(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux searches for a second mount on the same volume")
	}
	parent := t.TempDir()
	repo, outside := filepath.Join(parent, "repo"), filepath.Join(parent, "outside")
	nested, route := filepath.Join(repo, "docs", "out"), filepath.Join(parent, "route")
	for _, dir := range []string{nested, outside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Sorts before docs, so the search must continue past it.
	private := filepath.Join(repo, "a-private")
	if err := os.Mkdir(private, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(nested, route); err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]bool{route: true, outside: false} {
		if got, err := DirectoryWithinAny(dir, []string{private, repo}); err != nil || got != want {
			t.Fatalf("DirectoryWithinAny(%s) = %v, %v; want %v", dir, got, err, want)
		}
	}
}
