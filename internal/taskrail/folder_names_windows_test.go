package taskrail

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// T-576: a junction above or at the root is another name of the folder. One
// inside the repository could redirect managed files, so it stays refused.
func TestDiscoverPathsThroughAJunction(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	projects := filepath.Join(base, "projects")
	repo, linked := filepath.Join(projects, "repo"), filepath.Join(projects, "repo-linked")
	makeNamedRepository(t, repo)
	above, root := filepath.Join(base, "above"), filepath.Join(base, "root")
	makeJunction(t, above, projects)
	makeJunction(t, root, repo)

	want, wantLinked := discoverNamed(t, repo), discoverNamed(t, linked)
	for start, want := range map[string]Paths{
		filepath.Join(above, "repo"):         want,
		filepath.Join(above, "repo", "docs"): want,
		root:                                 want,
		filepath.Join(root, "docs"):          want,
		filepath.Join(above, "repo-linked"):  wantLinked,
	} {
		if got := discoverNamed(t, start); got != want {
			t.Errorf("from %s:\n got  %+v\n want %+v", start, got, want)
		}
	}
	if !sameGitLocation(filepath.Join(root, ".git"), want.GitDir) {
		t.Error("Git's path through the junction is taken for another repository")
	}

	notes := filepath.Join("docs", "notes.md")
	if got, err := physicalFile(filepath.Join(root, notes)); err != nil || got != filepath.Join(repo, notes) {
		t.Errorf("file through a junction = %s, %v", got, err)
	}
	if got := (&Service{paths: want}).resolveRepoPath(filepath.Join(above, "repo", notes)); got != filepath.Join(repo, notes) {
		t.Errorf("import source through a junction = %s", got)
	}

	// Git writes the path that the user typed into the worktree's pointer.
	writeFile(t, filepath.Join(linked, ".git"), "gitdir: "+filepath.ToSlash(filepath.Join(above, "repo", ".git", "worktrees", "linked"))+"\n")
	if got := discoverNamed(t, linked); got != wantLinked {
		t.Errorf("pointer through a junction:\n got  %+v\n want %+v", got, wantLinked)
	}

	outside := filepath.Join(base, "outside")
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	makeJunction(t, filepath.Join(repo, ".taskrail", "local"), outside)
	for _, start := range []string{repo, root} {
		if paths, err := DiscoverPaths(start); err == nil || !strings.Contains(err.Error(), filepath.Join(repo, ".taskrail", "local")) {
			t.Errorf("junction inside the repository from %s: %+v, %v", start, paths, err)
		}
	}
}

// TestMain gives every other test a temporary directory with long names, so only
// this one starts from a short name (T-557, T-576).
func TestDiscoverPathsFromAShortName(t *testing.T) {
	t.Parallel()

	repo := filepath.Join(t.TempDir(), "a folder with a long name", "another repository")
	makeNamedRepository(t, repo)
	long, err := windows.UTF16PtrFromString(repo)
	if err != nil {
		t.Fatal(err)
	}
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	if _, err := windows.GetShortPathName(long, &buffer[0], uint32(len(buffer))); err != nil {
		t.Fatal(err)
	}
	short := windows.UTF16ToString(buffer)
	if !strings.Contains(filepath.Base(short), "~") {
		t.Skipf("the volume has no short names: %s", short)
	}
	want := discoverNamed(t, repo)
	if got := discoverNamed(t, filepath.Join(short, "docs")); got != want || got.RepoRoot != repo {
		t.Errorf("from %s:\n got  %+v\n want %+v", short, got, want)
	}
}

func makeJunction(t *testing.T, link, target string) {
	t.Helper()
	if output, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J %s %s: %v\n%s", link, target, err, output)
	}
}
