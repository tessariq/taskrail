package taskrail

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/tessariq/taskrail/internal/repolock"
)

func TestDiscoverPathsFallsBackWhenMarkerAbsent(t *testing.T) {
	repo := initGitRepo(t)

	paths, err := DiscoverPaths(repo)
	if err != nil {
		t.Fatalf("discover paths: %v", err)
	}

	assertDefaultLayout(t, repo, paths, legacyLayoutVersion)
}

func TestDiscoverPathsReadsMarkerWithDefaultLayout(t *testing.T) {
	repo := initGitRepo(t)
	writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"),
		"layout_version: 1\nspecs_dir: specs\nplanning_dir: planning\n")

	paths, err := DiscoverPaths(repo)
	if err != nil {
		t.Fatalf("discover paths: %v", err)
	}

	// A legacy marker must resolve identically to the unmarked fallback.
	assertDefaultLayout(t, repo, paths, legacyLayoutVersion)
}

func TestDiscoverPathsResolvesFromMarkerLocations(t *testing.T) {
	repo := initGitRepo(t)
	writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"),
		"layout_version: 1\nspecs_dir: product/specs\nplanning_dir: work/planning\n")

	paths, err := DiscoverPaths(repo)
	if err != nil {
		t.Fatalf("discover paths: %v", err)
	}

	wantPlanning := filepath.Join(repo, "work", "planning")
	if paths.SpecsDir != filepath.Join(repo, "product", "specs") {
		t.Fatalf("specs dir: got %q", paths.SpecsDir)
	}
	if paths.PlanningDir != wantPlanning {
		t.Fatalf("planning dir: got %q", paths.PlanningDir)
	}
	if paths.TasksDir != filepath.Join(wantPlanning, "tasks") {
		t.Fatalf("tasks dir: got %q", paths.TasksDir)
	}
	if paths.StateFile != filepath.Join(wantPlanning, "STATE.md") {
		t.Fatalf("state file: got %q", paths.StateFile)
	}
}

func TestDiscoverPathsDefaultsMissingMarkerFields(t *testing.T) {
	repo := initGitRepo(t)
	writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), "layout_version: 1\n")

	paths, err := DiscoverPaths(repo)
	if err != nil {
		t.Fatalf("discover paths: %v", err)
	}

	assertDefaultLayout(t, repo, paths, legacyLayoutVersion)
}

func TestDiscoverPathsRejectsEscapingMarkerLocation(t *testing.T) {
	cases := map[string]string{
		"planning_dir": "layout_version: 1\nplanning_dir: ../../outside\n",
		"specs_dir":    "layout_version: 1\nspecs_dir: ../../outside\n",
	}
	for name, config := range cases {
		t.Run(name, func(t *testing.T) {
			repo := initGitRepo(t)
			writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), config)

			if _, err := DiscoverPaths(repo); err == nil {
				t.Fatalf("expected error for %s escaping repo root", name)
			}
		})
	}
}

func TestDiscoverPathsRejectsMalformedMarker(t *testing.T) {
	repo := initGitRepo(t)
	writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), "layout_version: [not-an-int\n")

	if _, err := DiscoverPaths(repo); err == nil {
		t.Fatal("expected error for malformed layout config")
	}
}

// assertDefaultLayout checks the default committed layout. layoutVersion is the
// version the marker under test resolves to, which selects the state schema, so
// a marker predating the versioning ("older") is asserted as the 0 it records
// rather than silently reported as the current layout.
func assertDefaultLayout(t *testing.T, repo string, paths Paths, layoutVersion int) {
	t.Helper()
	planning := filepath.Join(repo, "planning")
	artifacts := filepath.Join(planning, "artifacts")
	want := Paths{
		RepoRoot:      repo,
		ManagedRoot:   repo,
		WorktreeRoot:  repo,
		GitDir:        filepath.Join(repo, ".git"),
		GitCommonDir:  filepath.Join(repo, ".git"),
		ConfigFile:    filepath.Join(repo, ".taskrail", "config.yml"),
		LayoutVersion: layoutVersion,
		StorageRoot:   repo,
		LockRoot:      filepath.Join(repo, ".git", "taskrail"),
		// Discovery resolves the committed context until a local marker exists.
		Storage:            committedStorage(),
		LogicalSpecsDir:    "specs",
		LogicalPlanningDir: "planning",
		LogicalPromptsDir:  ".taskrail/prompts",

		SpecsDir:     filepath.Join(repo, "specs"),
		PlanningDir:  planning,
		PromptsDir:   filepath.Join(repo, ".taskrail", "prompts"),
		TasksDir:     filepath.Join(planning, "tasks"),
		ArtifactsDir: artifacts,
		VerifyDir:    filepath.Join(artifacts, "verify"),
		RuntimeDir:   filepath.Join(repo, ".taskrail", "runtime"),
		StateFile:    filepath.Join(planning, "STATE.md"),
	}
	if paths != want {
		t.Fatalf("layout mismatch:\n got  %+v\n want %+v", paths, want)
	}
}

func TestDiscoverPathsLayout2LocalContextFromDescendant(t *testing.T) {
	repo := initGitRepo(t)
	writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker("local", "product/specs", "work/planning"))
	descendant := filepath.Join(repo, "src", "nested")
	if err := os.MkdirAll(descendant, 0o755); err != nil {
		t.Fatal(err)
	}

	paths, err := DiscoverPaths(descendant)
	if err != nil {
		t.Fatalf("discover paths: %v", err)
	}
	overlay := filepath.Join(repo, ".taskrail", "local")
	if paths.ManagedRoot != repo || paths.WorktreeRoot != repo || paths.StorageRoot != overlay {
		t.Fatalf("root identities = managed %q worktree %q storage %q", paths.ManagedRoot, paths.WorktreeRoot, paths.StorageRoot)
	}
	if paths.SpecsDir != filepath.Join(overlay, "product", "specs") || paths.PlanningDir != filepath.Join(overlay, "work", "planning") {
		t.Fatalf("mapped semantic paths = specs %q planning %q", paths.SpecsDir, paths.PlanningDir)
	}
	if paths.PromptsDir != filepath.Join(overlay, "prompts") || paths.RuntimeDir != filepath.Join(overlay, "runtime") {
		t.Fatalf("local operational paths = prompts %q runtime %q", paths.PromptsDir, paths.RuntimeDir)
	}
	if paths.LogicalSpecsDir != "product/specs" || paths.LogicalPlanningDir != "work/planning" || paths.LogicalPromptsDir != ".taskrail/prompts" {
		t.Fatalf("logical identities changed: %+v", paths)
	}
	wantRepo := repolock.Repository{Root: repo, GitCommonDir: filepath.Join(repo, ".git"), Mode: repolock.ModeLocal}
	if got := paths.LockRepository(); got != wantRepo {
		t.Fatalf("lock repository = %+v, want %+v", got, wantRepo)
	}
}

func TestDiscoverRecoveryPathsAdmitsFencedLocalPromotionCandidate(t *testing.T) {
	repo := initGitRepo(t)
	writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), "layout_version: 2\nspecs_dir: specs\nplanning_dir: planning\nstorage_mode: committed\nimplementation_review_max_rounds: 1\nmigration_fence:\n  from_layout_version: 2\n  from_storage_mode: local\n  transaction_id: 0123456789abcdef0123456789abcdef\n")
	for _, dir := range []string{
		filepath.Join(repo, ".taskrail", "local", "specs"),
		filepath.Join(repo, ".taskrail", "local", "planning"),
		filepath.Join(repo, ".taskrail", "local", "prompts"),
		filepath.Join(repo, ".taskrail", "local", "runtime"),
		filepath.Join(repo, "specs"),
		filepath.Join(repo, "planning"),
		filepath.Join(repo, ".taskrail", "prompts"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("make fixture directory: %v", err)
		}
	}
	paths, err := DiscoverRecoveryPaths(repo)
	if err != nil {
		t.Fatalf("discover fenced promotion recovery paths: %v", err)
	}
	if paths.Storage.Mode != StorageLocal {
		t.Fatalf("recovery storage mode = %q, want local", paths.Storage.Mode)
	}
}

func TestDiscoverPathsLinkedWorktreePreservesGitIdentities(t *testing.T) {
	repo := realGitRepo(t)
	linked := filepath.Join(t.TempDir(), "linked")
	runGit(t, repo, "worktree", "add", "-b", "linked-test", linked)
	writeFile(t, filepath.Join(linked, ".taskrail", "config.yml"), layout2Marker("committed", "specs", "planning"))
	if err := os.MkdirAll(filepath.Join(linked, "planning", "tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	worktreeBefore := snapshotTree(t, linked)
	commonBefore := snapshotTree(t, repo)

	paths, err := DiscoverPaths(filepath.Join(linked, "planning", "tasks"))
	if err != nil {
		t.Fatalf("discover linked worktree: %v", err)
	}
	if paths.WorktreeRoot != linked || paths.ManagedRoot != linked {
		t.Fatalf("worktree roots = %q / %q", paths.WorktreeRoot, paths.ManagedRoot)
	}
	wantCommon := filepath.Join(repo, ".git")
	commonInfo, commonErr := os.Stat(paths.GitCommonDir)
	wantCommonInfo, wantCommonErr := os.Stat(wantCommon)
	if paths.GitDir == paths.GitCommonDir || commonErr != nil || wantCommonErr != nil || !os.SameFile(commonInfo, wantCommonInfo) {
		t.Fatalf("git identities = dir %q common %q", paths.GitDir, paths.GitCommonDir)
	}
	if paths.LockRoot != filepath.Join(paths.GitCommonDir, "taskrail") {
		t.Fatalf("lock root = %q", paths.LockRoot)
	}
	if !reflect.DeepEqual(snapshotTree(t, linked), worktreeBefore) || !reflect.DeepEqual(snapshotTree(t, repo), commonBefore) {
		t.Fatal("successful discovery changed worktree, index, or Git-common metadata")
	}
}

func TestDiscoverPathsSupportsNonGitCommittedAncestor(t *testing.T) {
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker("committed", "specs", "planning"))
	descendant := filepath.Join(repo, "a", "b")
	if err := os.MkdirAll(descendant, 0o755); err != nil {
		t.Fatal(err)
	}

	paths, err := DiscoverPaths(descendant)
	if err != nil {
		t.Fatalf("discover non-git repository: %v", err)
	}
	if paths.WorktreeRoot != "" || paths.GitDir != "" || paths.GitCommonDir != "" {
		t.Fatalf("non-git context has git identities: %+v", paths)
	}
	if paths.LockRoot != filepath.Join(repo, ".taskrail", "runtime") || paths.LockRepository().Mode != repolock.ModeCommitted {
		t.Fatalf("non-git lock context = root %q repo %+v", paths.LockRoot, paths.LockRepository())
	}
}

// The plan of an outer worktree is never the plan of a worktree or repository inside it (T-542).
func TestDiscoverPathsStopsAtNestedWorktree(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"local", "committed"} {
		outer := initGitRepo(t)
		writeFile(t, markerPath(outer), layout2Marker(mode, "specs", "planning"))
		linked, independent := filepath.Join(outer, ".claude", "worktrees", "x"), filepath.Join(outer, "lib")
		linkedGitDir := filepath.Join(outer, ".git", "worktrees", "x")
		writeFile(t, filepath.Join(linkedGitDir, "commondir"), "../..\n")
		writeFile(t, filepath.Join(linked, ".git"), "gitdir: "+linkedGitDir+"\n")
		if err := os.MkdirAll(filepath.Join(independent, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		for nested, common := range map[string]string{
			linked:      filepath.Join(outer, ".git"),
			independent: filepath.Join(independent, ".git"),
		} {
			start := filepath.Join(nested, "sub", taskrailConfigDir, "empty")
			if err := os.MkdirAll(start, 0o755); err != nil {
				t.Fatal(err)
			}
			paths, err := DiscoverPaths(start)
			if err != nil {
				t.Errorf("%s outer plan: %v", mode, err)
				continue
			}
			if paths.ManagedRoot != nested || paths.LayoutVersion != legacyLayoutVersion || paths.LockRoot != filepath.Join(common, "taskrail") {
				t.Errorf("%s outer plan: root %s, layout %d, lock %s", mode, paths.ManagedRoot, paths.LayoutVersion, paths.LockRoot)
			}
		}
	}
}

// A link chooses where the shell is, not which repository, lock, or Git directory is meant (T-557).
func TestDiscoverPathsResolvesTheInvocationDirectory(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	repo, linked, other := filepath.Join(base, "real", "repo"), filepath.Join(base, "real", "linked"), filepath.Join(base, "other")
	linkedGitDir := filepath.Join(repo, ".git", "worktrees", "linked")
	writeFile(t, markerPath(repo), layout2Marker("local", "specs", "planning"))
	writeFile(t, filepath.Join(linkedGitDir, "commondir"), "../..\n")
	writeFile(t, filepath.Join(linked, ".git"), "gitdir: "+linkedGitDir+"\n")
	for _, dir := range []string{filepath.Join(repo, "docs"), filepath.Join(other, ".git"), filepath.Join(other, "docs")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{
		filepath.Join(base, "parent"):   filepath.Join(base, "real"),
		filepath.Join(base, "root"):     repo,
		filepath.Join(repo, "inner"):    filepath.Join(repo, "docs"),
		filepath.Join(repo, "to-other"): filepath.Join(other, "docs"),
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}
	want := map[string]Paths{}
	discover := func(root string) {
		t.Helper()
		paths, err := DiscoverPaths(root)
		if err != nil {
			t.Fatalf("discover %s: %v", root, err)
		}
		want[root] = paths
	}
	discover(repo)
	discover(linked)
	discover(other)
	assertSame := func(start, root string) {
		t.Helper()
		if paths, err := DiscoverPaths(start); err != nil || paths != want[root] {
			t.Errorf("from %s:\n got  %+v (%v)\n want %+v", start, paths, err, want[root])
		}
	}
	assertSame(filepath.Join(base, "parent", "repo", "docs"), repo)
	assertSame(filepath.Join(base, "root"), repo)
	assertSame(filepath.Join(repo, "inner"), repo)
	assertSame(filepath.Join(repo, "to-other"), other)
	assertSame(filepath.Join(base, "parent", "linked"), linked)

	// A repository that was moved, with a link left in its place, keeps such pointers.
	writeFile(t, filepath.Join(linked, ".git"), "gitdir: "+filepath.Join(base, "root", ".git", "worktrees", "linked")+"\n")
	assertSame(linked, linked)

	bareGitDir := filepath.Join(base, "real", "bare.git", "worktrees", "linked")
	writeFile(t, filepath.Join(bareGitDir, "commondir"), "../..\n")
	writeFile(t, filepath.Join(linked, ".git"), "gitdir: "+bareGitDir+"\n")
	discover(linked)
	writeFile(t, filepath.Join(linked, ".git"), "gitdir: "+filepath.Join(base, "parent", "bare.git", "worktrees", "linked")+"\n")
	assertSame(linked, linked)
	writeFile(t, filepath.Join(linked, ".git"), "gitdir: "+linkedGitDir+"\n")

	// A pointer through a link inside the worktree stays refused.
	if err := os.Symlink(filepath.Join(base, "real"), filepath.Join(linked, "meta")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(linked, ".git"), "gitdir: meta/repo/.git/worktrees/linked\n")
	if _, err := DiscoverPaths(linked); err == nil || !strings.Contains(err.Error(), "symlink "+filepath.Join(linked, "meta")) {
		t.Errorf("pointer through a link inside the worktree: %v", err)
	}
	writeFile(t, filepath.Join(linked, ".git"), "gitdir: "+linkedGitDir+"\n")

	// Git writes a relative path to the shared directory, so one through a link is refused.
	writeFile(t, filepath.Join(linkedGitDir, "commondir"), filepath.Join(base, "root", ".git")+"\n")
	if _, err := DiscoverPaths(linked); err == nil || !strings.Contains(err.Error(), "symlink "+filepath.Join(base, "root")) {
		t.Errorf("shared Git directory through a link: %v", err)
	}
	writeFile(t, filepath.Join(linkedGitDir, "commondir"), "../..\n")

	// Git means the submodule there, not the repository around it.
	module := filepath.Join(repo, ".git", "modules", "sub")
	for _, gitDir := range []string{module, filepath.Join(repo, ".git")} {
		writeFile(t, filepath.Join(gitDir, "HEAD"), "ref: refs/heads/main\n")
		for _, dir := range []string{"objects", "refs"} {
			if err := os.MkdirAll(filepath.Join(gitDir, dir), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	assertSame(filepath.Join(repo, ".git", "refs"), repo)
	if paths, err := DiscoverPaths(filepath.Join(module, "refs")); err == nil || !strings.Contains(err.Error(), module+" is a Git directory") {
		t.Errorf("inside a submodule's Git directory: %s, %v", paths.RepoRoot, err)
	}

	// A link at .git itself stays refused, also when only the pointer reaches it.
	moved := filepath.Join(base, "moved")
	if err := os.Rename(filepath.Join(repo, ".git"), moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, filepath.Join(repo, ".git")); err != nil {
		t.Fatal(err)
	}
	for _, start := range []string{repo, linked} {
		if _, err := DiscoverPaths(start); err == nil || !strings.Contains(err.Error(), "symlink "+filepath.Join(repo, ".git")) {
			t.Errorf("linked .git from %s: %v", start, err)
		}
	}
	bareLink := filepath.Join(base, "bare-link")
	if err := os.Symlink(filepath.Join(base, "real", "bare.git"), bareLink); err != nil {
		t.Fatal(err)
	}
	for _, pointer := range []string{
		filepath.Join(repo, ".git", "modules", "sub"),
		filepath.Join(bareLink, "worktrees", "linked"),
	} {
		if got := physicalGitPointer(pointer); got != pointer {
			t.Errorf("%s was resolved to %s", pointer, got)
		}
	}
}

func TestDiscoverPathsRejectsLocalWithoutGit(t *testing.T) {
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker("local", "specs", "planning"))

	_, err := DiscoverPaths(repo)
	if err == nil || MachineFailureFor(err).Code != MachineCodeRepositoryInvalid || !strings.Contains(err.Error(), "requires a Git worktree") {
		t.Fatalf("local non-git error = %v", err)
	}
}

func TestDiscoverPathsRefusesMismatchMixedAndUnsafeTraversal(t *testing.T) {
	t.Run("managed root differs from worktree", func(t *testing.T) {
		repo := initGitRepo(t)
		nested := filepath.Join(repo, "nested")
		writeFile(t, filepath.Join(nested, ".taskrail", "config.yml"), layout2Marker("committed", "specs", "planning"))
		if _, err := DiscoverPaths(nested); err == nil || !strings.Contains(err.Error(), "does not match Git worktree root") {
			t.Fatalf("mismatch error = %v", err)
		}
	})

	for _, tc := range []struct {
		name string
		mode string
		path string
	}{
		{name: "committed bytes in local mode", mode: "local", path: "planning/STATE.md"},
		{name: "local bytes in committed mode", mode: "committed", path: ".taskrail/local/planning/STATE.md"},
		{name: "local runtime bytes in committed mode", mode: "committed", path: ".taskrail/local/runtime/origin.json"},
		{name: "unknown local bytes in committed mode", mode: "committed", path: ".taskrail/local/unexpected/decoy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := initGitRepo(t)
			writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker(tc.mode, "specs", "planning"))
			writeFile(t, filepath.Join(repo, filepath.FromSlash(tc.path)), "decoy")
			before := snapshotTree(t, repo)
			paths, err := DiscoverPaths(repo)
			if err == nil || !strings.Contains(err.Error(), "mixed committed/local") {
				t.Fatalf("mixed-state error = %v", err)
			}
			if paths != (Paths{}) {
				t.Fatalf("refusal returned fallback paths: %+v", paths)
			}
			if after := snapshotTree(t, repo); !reflect.DeepEqual(after, before) {
				t.Fatalf("discovery refusal changed repository: before=%v after=%v", before, after)
			}
		})
	}

	t.Run("symlink traversal", func(t *testing.T) {
		repo := initGitRepo(t)
		writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker("committed", "linked/specs", "planning"))
		if err := os.Symlink(t.TempDir(), filepath.Join(repo, "linked")); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		alias := filepath.Join(t.TempDir(), "alias")
		if err := os.Symlink(repo, alias); err != nil {
			t.Fatal(err)
		}
		for _, start := range []string{repo, alias} {
			if _, err := DiscoverPaths(start); err == nil || !strings.Contains(err.Error(), "symlink "+filepath.Join(repo, "linked")) {
				t.Fatalf("symlink error from %s = %v", start, err)
			}
		}
	})

	// The writers open every directory above the repository, so this has to refuse
	// before they report a pending recovery instead (T-576).
	t.Run("parent that cannot be read", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("needs POSIX permissions and an ordinary user")
		}
		parent := filepath.Join(t.TempDir(), "parent")
		repo := filepath.Join(parent, "repo")
		writeFile(t, markerPath(repo), layout2Marker("committed", "specs", "planning"))
		writeFile(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
		if err := os.Chmod(parent, 0o311); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(parent, 0o755) })
		if _, err := DiscoverPaths(repo); err == nil || !strings.Contains(err.Error(), "read directory "+parent) {
			t.Fatalf("unreadable parent error = %v", err)
		}
	})

	t.Run("special traversal entry", func(t *testing.T) {
		repo := initGitRepo(t)
		writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker("committed", "blocked/specs", "planning"))
		writeFile(t, filepath.Join(repo, "blocked"), "not a directory")
		if _, err := DiscoverPaths(repo); err == nil || !strings.Contains(err.Error(), "non-directory") {
			t.Fatalf("special traversal error = %v", err)
		}
	})

	t.Run("special semantic root", func(t *testing.T) {
		repo := initGitRepo(t)
		writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker("committed", "specs", "planning"))
		writeFile(t, filepath.Join(repo, "specs"), "not a directory")
		if _, err := DiscoverPaths(repo); err == nil || !strings.Contains(err.Error(), "non-directory") {
			t.Fatalf("special root error = %v", err)
		}
	})

	t.Run("case alias", func(t *testing.T) {
		repo := initGitRepo(t)
		writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker("committed", "specs", "planning"))
		if err := os.Mkdir(filepath.Join(repo, ".TASKRAIL"), 0o755); errors.Is(err, os.ErrExist) {
			t.Skip("case-insensitive filesystem prevents creating a distinct alias")
		} else if err != nil {
			t.Fatal(err)
		}
		if _, err := DiscoverPaths(repo); err == nil || !strings.Contains(err.Error(), "alias") {
			t.Fatalf("alias error = %v", err)
		}
	})

	t.Run("inactive committed path alias", func(t *testing.T) {
		repo := initGitRepo(t)
		writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker("local", "specs", "planning"))
		if err := os.Mkdir(filepath.Join(repo, "Planning"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := DiscoverPaths(repo); err == nil || !strings.Contains(err.Error(), "alias") {
			t.Fatalf("inactive alias error = %v", err)
		}
	})

	t.Run("unicode normalization alias", func(t *testing.T) {
		repo := initGitRepo(t)
		writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker("committed", "caf\u00e9/specs", "planning"))
		if err := os.Mkdir(filepath.Join(repo, "cafe\u0301"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := DiscoverPaths(repo); err == nil || !strings.Contains(err.Error(), "alias") {
			t.Fatalf("unicode alias error = %v", err)
		}
	})
}

func TestDiscoverPathsLayout2StrictRefusalsAreReadOnly(t *testing.T) {
	cases := map[string]string{
		"unknown field": layout2Marker("committed", "specs", "planning") + "surprise: true\n",
		"bad fence":     layout2Marker("committed", "specs", "planning") + "migration_fence:\n  from_layout_version: 2\n  transaction_id: 0123456789abcdef0123456789abcdef\n",
	}
	for name, marker := range cases {
		t.Run(name, func(t *testing.T) {
			repo := initGitRepo(t)
			writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), marker)
			before := snapshotTree(t, repo)
			if _, err := DiscoverPaths(repo); err == nil {
				t.Fatal("expected strict refusal")
			}
			if after := snapshotTree(t, repo); !reflect.DeepEqual(after, before) {
				t.Fatalf("strict refusal changed repository: before=%v after=%v", before, after)
			}
		})
	}
}

// The exact fenced shape: every ordinary command refuses it as
// migration_in_progress naming the recovery command, while the recovery
// discovery alone admits it as the committed layout-2 context it pins.
func TestDiscoverPathsFencedMarkerAdmittedOnlyByRecovery(t *testing.T) {
	t.Parallel()

	repo := initGitRepo(t)
	seedFixtureTree(t, repo)
	marker := "layout_version: 2\nspecs_dir: specs\nplanning_dir: planning\nstorage_mode: committed\nimplementation_review_max_rounds: 1\nmigration_fence:\n  from_layout_version: 1\n  transaction_id: 0123456789abcdef0123456789abcdef\n"
	writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), marker)

	_, err := DiscoverPaths(repo)
	if failure := MachineFailureFor(err); failure.Code != MachineCodeMigrationInProgress {
		t.Fatalf("code = %q, want migration_in_progress (%v)", failure.Code, err)
	}
	if !strings.Contains(err.Error(), "taskrail recover 0123456789abcdef0123456789abcdef") {
		t.Fatalf("refusal does not name the recovery path: %v", err)
	}

	paths, err := DiscoverRecoveryPaths(repo)
	if err != nil {
		t.Fatalf("recovery discovery refused the fenced marker: %v", err)
	}
	if paths.PlanningDir != filepath.Join(repo, "planning") || paths.Storage.Mode != StorageCommitted {
		t.Fatalf("recovery paths = %+v, want the fenced committed context", paths)
	}
}

func TestDiscoverPathsMissingRootRefuses(t *testing.T) {
	_, err := DiscoverPaths(t.TempDir())
	if err == nil || MachineFailureFor(err).Code != MachineCodeNotInitialized {
		t.Fatalf("missing-root error = %v", err)
	}
}

func layout2Marker(mode, specs, planning string) string {
	return "layout_version: 2\nspecs_dir: " + specs + "\nplanning_dir: " + planning + "\nstorage_mode: " + mode + "\nimplementation_review_max_rounds: 2\n"
}

func TestRealGitRepoDisablesBackgroundMaintenance(t *testing.T) {
	realGitRepoBeforeFirstCommit(t, func(repo string) {
		if err := exec.Command("git", "-C", repo, "rev-parse", "--verify", "HEAD").Run(); err == nil {
			t.Fatal("fixture already has a commit before maintenance configuration is observed")
		}
		for key, want := range map[string]string{
			"gc.auto":          "0",
			"maintenance.auto": "false",
		} {
			output, err := exec.Command("git", "-C", repo, "config", "--get", key).Output()
			if err != nil {
				t.Fatalf("read %s: %v", key, err)
			}
			if got := strings.TrimSpace(string(output)); got != want {
				t.Fatalf("%s = %q, want %q", key, got, want)
			}
		}
	})
}

func realGitRepo(t *testing.T) string {
	return realGitRepoBeforeFirstCommit(t, nil)
}

func realGitRepoBeforeFirstCommit(t *testing.T, inspect func(string)) string {
	t.Helper()
	repo := t.TempDir()
	runGit(t, repo, "init")
	runGit(t, repo, "config", "user.email", "test@example.com")
	runGit(t, repo, "config", "user.name", "Test")
	runGit(t, repo, "config", "gc.auto", "0")
	runGit(t, repo, "config", "maintenance.auto", "false")
	writeFile(t, filepath.Join(repo, "README.md"), "fixture\n")
	runGit(t, repo, "add", "README.md")
	if inspect != nil {
		inspect(repo)
	}
	runGit(t, repo, "commit", "-m", "fixture")
	return repo
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
}
