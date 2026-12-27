package taskrail

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// T-576: a filesystem that accepts another name for a folder must give the paths,
// and so the lock, of its own name. One that does not has two folders there, and
// they stay two repositories.
func TestDiscoverPathsAcceptsEveryNameOfAFolder(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	for own, others := range map[string][]string{
		filepath.Join("Projects", "Repo"): {
			filepath.Join("Projects", "repo"), filepath.Join("projects", "Repo"), filepath.Join("PROJECTS", "REPO"),
		},
		"caf\u00e9":   {"cafe\u0301"},
		"stra\u00dfe": {"STRASSE"}, // equal on APFS, but not in Unicode simple case folding
	} {
		makeNamedRepository(t, filepath.Join(base, own))
		want, wantLinked := discoverNamed(t, filepath.Join(base, own)), discoverNamed(t, filepath.Join(base, own+"-linked"))
		if want.RepoRoot != filepath.Join(base, own) || wantLinked.LockRoot != want.LockRoot {
			t.Fatalf("own name %s: root %s, locks %s and %s", own, want.RepoRoot, want.LockRoot, wantLinked.LockRoot)
		}
		for _, other := range others {
			path := filepath.Join(base, other)
			if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
				makeNamedRepository(t, path)
				if got := discoverNamed(t, path); got.RepoRoot != path || got.LockRoot == want.LockRoot {
					t.Errorf("%s is a folder of its own, but got root %s and lock %s", other, got.RepoRoot, got.LockRoot)
				}
			} else if got := discoverNamed(t, filepath.Join(path, "docs")); got != want {
				t.Errorf("from %s:\n got  %+v\n want %+v", other, got, want)
			} else if got := discoverNamed(t, path+"-linked"); got != wantLinked {
				t.Errorf("from the linked worktree of %s:\n got  %+v\n want %+v", other, got, wantLinked)
			}
			// Also after a folder with a similar name appeared beside it.
			if got := discoverNamed(t, filepath.Join(base, own)); got != want {
				t.Errorf("own name beside %s:\n got  %+v\n want %+v", other, got, want)
			}
		}
		assertInnerAliasRefused(t, filepath.Join(base, own), filepath.Join(base, others[0]))
	}
}

// Git keeps the records of all worktrees in one directory, under the names of their
// folders, wherever those are (T-576).
func TestDiscoverPathsKeepsSimilarWorktreesApart(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	common := filepath.Join(base, "main.git")
	first, second := filepath.Join(common, "worktrees", "tree"), filepath.Join(common, "worktrees", "Tree")
	writeFile(t, filepath.Join(first, "commondir"), "../..\n")
	pointer, wantSecond := second, second
	if exists(second) { // One record with two names, so the pointer uses the other ones.
		pointer, wantSecond = filepath.Join(base, "MAIN.git", "worktrees", "Tree"), first
	} else {
		writeFile(t, filepath.Join(second, "commondir"), "../..\n")
	}
	writeFile(t, filepath.Join(base, "a", "tree", ".git"), "gitdir: "+first+"\n")
	writeFile(t, filepath.Join(base, "b", "Tree", ".git"), "gitdir: "+pointer+"\n")
	for worktree, want := range map[string]string{
		filepath.Join(base, "a", "tree"): first, filepath.Join(base, "b", "Tree"): wantSecond,
	} {
		if paths := discoverNamed(t, worktree); paths.GitDir != want || paths.GitCommonDir != common {
			t.Errorf("%s: Git directory %s, shared %s", worktree, paths.GitDir, paths.GitCommonDir)
		}
	}

	// Inside a worktree such a pair stays refused.
	inner := filepath.Join(base, "inner")
	writeFile(t, filepath.Join(inner, ".git"), "gitdir: meta/git\n")
	writeFile(t, filepath.Join(inner, "meta", "git", "HEAD"), "ref: refs/heads/main\n")
	if err := os.Mkdir(filepath.Join(inner, "Meta"), 0o755); errors.Is(err, os.ErrExist) {
		return
	} else if err != nil {
		t.Fatal(err)
	}
	if _, err := DiscoverPaths(inner); err == nil || !strings.Contains(err.Error(), "path alias for meta") {
		t.Errorf("alias on the way to the Git directory: %v", err)
	}
}

// makeNamedRepository also makes a linked worktree beside root, whose pointer
// has another case, as after a rename that changed only the case.
func makeNamedRepository(t *testing.T, root string) {
	t.Helper()
	gitDir := filepath.Join(root, ".git", "worktrees", "linked")
	writeFile(t, markerPath(root), layout2Marker("local", "specs", "planning"))
	writeFile(t, filepath.Join(root, "docs", "notes.md"), "notes\n")
	writeFile(t, filepath.Join(gitDir, "commondir"), "../..\n")
	pointer := gitDir
	if other := filepath.Join(filepath.Dir(root), strings.ToUpper(filepath.Base(root))); exists(other) {
		pointer = filepath.Join(other, ".git", "worktrees", "linked")
	}
	writeFile(t, filepath.Join(root+"-linked", ".git"), "gitdir: "+pointer+"\n")
}

func discoverNamed(t *testing.T, start string) Paths {
	t.Helper()
	paths, err := DiscoverPaths(start)
	if err != nil {
		t.Errorf("discover %s: %v", start, err)
	}
	return paths
}

func assertInnerAliasRefused(t *testing.T, starts ...string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(starts[0], "Planning"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, start := range starts {
		if !sameDirectory(start, starts[0]) {
			continue
		}
		if _, err := DiscoverPaths(start); err == nil || !strings.Contains(err.Error(), "path alias for planning") {
			t.Errorf("alias inside the repository from %s: %v", start, err)
		}
	}
}
