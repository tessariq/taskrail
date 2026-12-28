package durablefs

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tessariq/taskrail/internal/repolock"
)

// Recovery may delete a file only when that file is provably its own and no byte
// is lost with it (T-513).
func TestSweepStagedRemovesOnlyProvenFiles(t *testing.T) {
	requireDirectoryPublication(t)
	const own, other = "0123456789abcdef0123456789abcdef", "fedcba9876543210fedcba9876543210"
	const older = stagedPrefix + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	named := func(transactionID, content string) string {
		digest := digestOf([]byte(content))
		if content == unfinished {
			digest = unfinished
		}
		name, err := stagedName(transactionID, digest)
		if err != nil {
			t.Fatal(err)
		}
		return name
	}
	for name, test := range map[string]struct {
		file, content string
		link          string // a second name of the file
		kept, refused bool
	}{
		"written":                             {file: named(own, "new"), content: "new"},
		"half written":                        {file: named(own, unfinished), content: "ne"},
		"half written by another transaction": {file: named(other, unfinished), content: "ne", kept: true},
		"not written yet":                     {file: named(own, "new")},
		"published":                           {file: named(own, "new"), content: "new", link: "a.md"},
		"published, then edited in place":     {file: named(own, "new"), content: "my edit", link: "a.md"},
		"published by an older build":         {file: older, content: "new", link: "a.md"},
		"a user's link to another file":       {file: older, content: "mine", link: "b.md", kept: true},
		"edited":                              {file: named(own, "new"), content: "my edit", kept: true, refused: true},
		"of another transaction":              {file: named(other, "new"), content: "new", kept: true},
		"a name that only looks like ours":    {file: older, content: "mine", kept: true},
		"an empty one of these":               {file: older, kept: true},
		"a user's file":                       {file: "a.md", content: "mine", kept: true},
		"a user's link between two own files": {file: "a.md", content: "mine", link: "b.md", kept: true},
	} {
		t.Run(name, func(t *testing.T) {
			repo := t.TempDir()
			if err := os.Mkdir(filepath.Join(repo, "plan"), 0o755); err != nil {
				t.Fatal(err)
			}
			mustWrite(t, filepath.Join(repo, "plan", test.file), []byte(test.content), 0o644)
			if test.link != "" {
				if err := os.Link(filepath.Join(repo, "plan", test.file), filepath.Join(repo, "plan", test.link)); err != nil {
					t.Fatal(err)
				}
			}
			request := lockRequest(repo)
			request.TransactionID = own
			lock, err := repolock.Acquire(t.Context(), request)
			if err != nil {
				t.Fatal(err)
			}
			root, err := Open(repo, lock)
			if err != nil {
				t.Fatal(err)
			}
			defer releaseTestRoot(t, root, lock)

			names := func() []string {
				entries, err := os.ReadDir(filepath.Join(repo, "plan"))
				if err != nil {
					t.Fatal(err)
				}
				var names []string
				for _, entry := range entries {
					names = append(names, entry.Name())
				}
				return names
			}
			before := names()
			for _, apply := range []bool{false, true} {
				found, err := root.SweepStaged("plan", []string{"a.md"}, apply)
				if errors.Is(err, ErrConflict) != test.refused || !test.refused && err != nil {
					t.Fatalf("apply=%t: %v", apply, err)
				}
				if (found == 0) != test.kept {
					t.Fatalf("apply=%t found %d files", apply, found)
				}
				if want := test.kept || !apply; slices.Contains(names(), test.file) != want {
					t.Fatalf("apply=%t left %q", apply, names())
				}
			}
			if test.link != "" && !slices.Contains(names(), test.link) || test.kept && !slices.Equal(names(), before) {
				t.Fatalf("%q became %q", before, names())
			}
		})
	}
}
