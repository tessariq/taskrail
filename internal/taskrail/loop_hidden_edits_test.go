package taskrail

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLoopFindsEditsHiddenSinceBaseline(t *testing.T) {
	root := realGitRepo(t)
	write := func(files map[string]string) {
		t.Helper()
		for name, data := range files {
			writeFile(t, filepath.Join(root, name), data)
		}
	}
	remove := func(name string) {
		t.Helper()
		if err := os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	flag := func(option string, names ...string) {
		t.Helper()
		runGit(t, root, append([]string{"update-index", option, "--"}, names...)...)
	}
	var hidden map[string]string
	// look compares with the last look, which it then replaces as the baseline.
	look := func(wantLeft, wantLost []string) {
		t.Helper()
		after, err := loopHiddenEdits(root)
		if err != nil {
			t.Fatal(err)
		}
		left, lost := changedHiddenEdits(root, hidden, after)
		if !slices.Equal(left, wantLeft) || !slices.Equal(lost, wantLost) {
			t.Fatalf("left %q, want %q; lost %q, want %q", left, wantLeft, lost, wantLost)
		}
		hidden = after
	}
	names := []string{"skip.txt", "assume.txt", "both.txt", "deleted.txt", "clean.txt", "mine.txt", "eol.txt", "in/kept.txt", "out/dropped.txt"}
	write(map[string]string{".gitattributes": "eol.txt text\n"})
	for _, name := range names {
		write(map[string]string{name: "committed\n"})
	}
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-m", "files")

	write(map[string]string{"mine.txt": "my local setting\n", "eol.txt": "committed\r\n"})
	flag("--skip-worktree", "mine.txt", "eol.txt")
	flag("--assume-unchanged", "clean.txt")
	look([]string{"mine.txt"}, nil)
	index := readBytes(t, filepath.Join(root, ".git", "index"))
	look(nil, nil) // the local edit is unchanged
	if readBytes(t, filepath.Join(root, ".git", "index")) != index {
		t.Fatal("the look changed the index of the user")
	}

	write(map[string]string{"skip.txt": "edited\n", "assume.txt": "edited\n", "both.txt": "edited\n"})
	remove("deleted.txt")
	flag("--skip-worktree", "skip.txt", "both.txt", "deleted.txt")
	flag("--assume-unchanged", "assume.txt", "both.txt")
	look([]string{"assume.txt", "both.txt", "deleted.txt", "skip.txt"}, nil)
	// The flags of these two were there before.
	write(map[string]string{"clean.txt": "edited\n", "mine.txt": "another setting\n"})
	look([]string{"clean.txt", "mine.txt"}, nil)
	write(map[string]string{"mine.txt": "committed\n"})
	look(nil, []string{"mine.txt"})

	// Without a flag, Git shows the edits itself.
	flag("--no-skip-worktree", names...)
	flag("--no-assume-unchanged", names...)
	look(nil, nil)
	runGit(t, root, "reset", "--hard")

	// Git cannot compare a file whose required filter fails. The flag hid that so far.
	flag("--skip-worktree", "clean.txt")
	runGit(t, root, "config", "filter.broken.clean", "false")
	runGit(t, root, "config", "filter.broken.required", "true")
	write(map[string]string{".git/info/attributes": "clean.txt filter=broken\n"})
	var err error
	if hidden, err = loopHiddenEdits(root); err != nil {
		t.Fatal(err)
	}
	look(nil, nil)
	write(map[string]string{"clean.txt": "edited\n"})
	look([]string{"clean.txt"}, nil)
	runGit(t, root, "config", "--remove-section", "filter.broken")
	flag("--no-skip-worktree", "clean.txt")
	runGit(t, root, "reset", "--hard")
	hidden = nil

	runGit(t, root, "sparse-checkout", "set", "--no-cone", "/in/")
	if fileExists(filepath.Join(root, "out", "dropped.txt")) {
		t.Fatal("the checkout is not sparse")
	}
	look(nil, nil)
}
