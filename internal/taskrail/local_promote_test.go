package taskrail

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tessariq/taskrail/internal/durabletx"
)

func TestLocalPromotePreviewsAndPublishesSemanticStateAtomically(t *testing.T) {
	t.Parallel()

	repo := t.TempDir()
	initLocalGitRepo(t, repo)
	requireRecoveryDirectoryDurability(t, repo)

	setup := newTestService(t, repo, time.Date(2026, 8, 28, 9, 0, 0, 0, time.UTC))
	if _, err := setup.Init(InitInput{Local: true}); err != nil {
		t.Fatalf("init local: %v", err)
	}
	local, err := NewService(repo)
	if err != nil {
		t.Fatalf("discover local storage: %v", err)
	}
	created, err := local.CreateTask(CreateTaskInput{Title: "Promoted task", SpecRef: "specs/v0.1.0.md#summary"})
	if err != nil {
		t.Fatalf("create local task: %v", err)
	}
	taskBefore := readFileString(t, filepath.Join(local.paths.TasksDir, created.TaskID+".md"))
	writeFile(t, filepath.Join(local.paths.PromptsDir, "v1", "task.md"), "local prompt\n")
	writeFile(t, filepath.Join(local.paths.ArtifactsDir, "keep.txt"), "local artifact\n")

	semanticBefore := snapshotTree(t, local.paths.StorageRoot)
	preview, err := local.LocalPromote(LocalPromoteInput{})
	if err != nil {
		t.Fatalf("preview local promotion: %v", err)
	}
	if preview.Applied || preview.SourceMode != string(StorageLocal) || preview.TargetMode != string(StorageCommitted) || !preview.Validation.Valid {
		t.Fatalf("preview = %+v", preview)
	}
	if got := snapshotTree(t, local.paths.StorageRoot); !reflect.DeepEqual(got, semanticBefore) {
		t.Fatal("preview changed local storage")
	}
	if _, err := os.Stat(filepath.Join(repo, "planning", "STATE.md")); !os.IsNotExist(err) {
		t.Fatalf("preview created committed state: %v", err)
	}
	ignoreEntry := LocalPromoteEntry{Path: ".gitignore", Kind: "config"}
	if _, err := os.Lstat(filepath.Join(repo, ".gitignore")); !os.IsNotExist(err) || !slices.Contains(preview.Writes, ignoreEntry) {
		t.Fatalf("preview must announce .gitignore without writing it: %+v, %v", preview.Writes, err)
	}

	applied, err := local.LocalPromote(LocalPromoteInput{Apply: true})
	if err != nil {
		t.Fatalf("apply local promotion: %v", err)
	}
	if !applied.Applied || !applied.Validation.Valid || !slices.Equal(applied.Writes, preview.Writes) {
		t.Fatalf("apply result = %+v, preview = %+v", applied, preview)
	}
	// Git shows exactly what the promotion reports as written, and no evidence.
	writeFile(t, filepath.Join(repo, "planning", "artifacts", "verify", "report.json"), "{}\n")
	written := make([]string, 0, len(applied.Writes))
	for _, entry := range applied.Writes {
		written = append(written, entry.Path)
	}
	if status := gitStatusPorcelain(t, repo); !slices.Equal(status, written) {
		t.Fatalf("git status after promotion = %v, want %v", status, written)
	}
	committed, err := NewService(repo)
	if err != nil {
		t.Fatalf("discover committed storage: %v", err)
	}
	if committed.paths.Storage.Mode != StorageCommitted {
		t.Fatalf("storage mode = %q, want committed", committed.paths.Storage.Mode)
	}
	if validation, err := committed.Validate(); err != nil || !validation.Valid {
		t.Fatalf("validate promoted state: %+v, %v", validation, err)
	}
	if _, err := os.Stat(filepath.Join(repo, "planning", "tasks", created.TaskID+".md")); err != nil {
		t.Fatalf("promoted task: %v", err)
	}
	if got := readFileString(t, filepath.Join(repo, "planning", "tasks", created.TaskID+".md")); got != taskBefore {
		t.Fatal("promoted task bytes differ from local source")
	}
	if _, err := os.Stat(filepath.Join(repo, ".taskrail", "local", "planning", "artifacts", "keep.txt")); err != nil {
		t.Fatalf("local artifact was not preserved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".taskrail", "local", "planning", "STATE.md")); !os.IsNotExist(err) {
		t.Fatalf("local semantic state remains after promotion: %v", err)
	}
}

func TestLocalPromotePreservesInstalledSkillsAndTheirExclusions(t *testing.T) {
	skipDurableSkillPublication(t)

	t.Parallel()

	repo := t.TempDir()
	initLocalGitRepo(t, repo)
	requireRecoveryDirectoryDurability(t, repo)
	setup := newTestService(t, repo, time.Now())
	installed, err := setup.Init(InitInput{Local: true, WithSkills: true, SkillVersion: "v9.9.9"})
	if err != nil {
		t.Fatalf("init local with skills: %v", err)
	}
	skillPath := installed.Skills[0].Path
	skillBefore := readFileString(t, filepath.Join(repo, filepath.FromSlash(skillPath)))
	local, err := NewService(repo)
	if err != nil {
		t.Fatalf("discover local storage: %v", err)
	}
	result, err := local.LocalPromote(LocalPromoteInput{Apply: true})
	if err != nil {
		t.Fatalf("promote local storage: %v", err)
	}
	if got := readFileString(t, filepath.Join(repo, filepath.FromSlash(skillPath))); got != skillBefore {
		t.Fatal("promotion changed installed skill bytes")
	}
	if len(result.Skills) == 0 {
		t.Fatal("promotion did not report installed skills")
	}
	for _, skill := range result.Skills {
		if skill.Action != "preserve_local" {
			t.Fatalf("skill result = %+v, want preserve_local", skill)
		}
	}
	exclude := readFileString(t, filepath.Join(repo, ".git", "info", "exclude"))
	if !strings.Contains(exclude, filepath.ToSlash(filepath.Dir(skillPath))) || !strings.Contains(exclude, ".taskrail/local/planning/artifacts/") || !strings.Contains(exclude, ".taskrail/local/runtime/") || strings.Contains(exclude, localStorageRoot+"\n") || strings.Contains(exclude, markerRelPath()) {
		t.Fatalf("promotion exclusion result:\n%s", exclude)
	}
}

func TestLocalPromoteWithSkillsMakesInstalledSkillsVisible(t *testing.T) {
	skipDurableSkillPublication(t)

	t.Parallel()

	repo := t.TempDir()
	initLocalGitRepo(t, repo)
	requireRecoveryDirectoryDurability(t, repo)
	setup := newTestService(t, repo, time.Now())
	installed, err := setup.Init(InitInput{Local: true, WithSkills: true, SkillVersion: "v9.9.9"})
	if err != nil {
		t.Fatalf("init local with skills: %v", err)
	}
	local, err := NewService(repo)
	if err != nil {
		t.Fatalf("discover local storage: %v", err)
	}
	before := snapshotTree(t, repo)
	skillBytes := make(map[string]string, len(installed.Skills))
	for _, skill := range installed.Skills {
		skillBytes[skill.Path] = readFileString(t, filepath.Join(repo, filepath.FromSlash(skill.Path)))
	}

	preview, err := local.LocalPromote(LocalPromoteInput{WithSkills: true})
	if err != nil {
		t.Fatalf("preview combined promotion: %v", err)
	}
	if preview.Applied || preview.SourceMode != string(StorageLocal) || preview.TargetMode != string(StorageCommitted) {
		t.Fatalf("preview = %+v", preview)
	}
	for _, skill := range preview.Skills {
		if skill.Action != "promote" {
			t.Fatalf("preview skill = %+v, want promote", skill)
		}
	}
	if got := snapshotTree(t, repo); !reflect.DeepEqual(got, before) {
		t.Fatal("combined preview changed repository bytes")
	}

	applied, err := local.LocalPromote(LocalPromoteInput{Apply: true, WithSkills: true})
	if err != nil {
		t.Fatalf("apply combined promotion: %v", err)
	}
	if !applied.Applied || len(applied.RemovedExclusions) == 0 {
		t.Fatalf("applied result = %+v", applied)
	}
	for _, skill := range installed.Skills {
		if got := readFileString(t, filepath.Join(repo, filepath.FromSlash(skill.Path))); got != skillBytes[skill.Path] {
			t.Fatalf("promoted skill %s bytes changed", skill.Path)
		}
	}
	exclude := readFileString(t, filepath.Join(repo, ".git", "info", "exclude"))
	for _, skill := range installed.Skills {
		if strings.Contains(exclude, filepath.ToSlash(filepath.Dir(skill.Path))) {
			t.Fatalf("skill exclusion remains for %s:\n%s", skill.Path, exclude)
		}
	}
}

func TestLocalPromoteWithSkillsCompletesPendingSkillState(t *testing.T) {
	skipDurableSkillPublication(t)

	t.Parallel()

	repo := t.TempDir()
	initLocalGitRepo(t, repo)
	requireRecoveryDirectoryDurability(t, repo)
	setup := newTestService(t, repo, time.Now())
	installed, err := setup.Init(InitInput{Local: true, WithSkills: true, SkillVersion: "v9.9.9"})
	if err != nil {
		t.Fatalf("init local with skills: %v", err)
	}
	runLocalGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "--allow-empty", "-qm", "initial")
	linked := filepath.Join(t.TempDir(), "linked")
	runLocalGit(t, repo, "worktree", "add", "--quiet", "--detach", linked)
	// A rule of the user still hides the marker. Both steps work and report it (T-558).
	exclude := filepath.Join(repo, ".git", "info", "exclude")
	writeFile(t, exclude, readFileString(t, exclude)+"config.yml\n")
	local, err := NewService(repo)
	if err != nil {
		t.Fatalf("discover local storage: %v", err)
	}
	if promoted, err := local.LocalPromote(LocalPromoteInput{Apply: true}); err != nil || promoted.Validation.Valid {
		t.Fatalf("semantic promotion = %+v, %v; want a finding about the marker", promoted.Validation, err)
	}
	committed, err := NewService(repo)
	if err != nil {
		t.Fatalf("discover pending committed storage: %v", err)
	}
	// Without its rule, a second step that managed .gitignore would write it again.
	if err := os.Remove(filepath.Join(repo, ".gitignore")); err != nil {
		t.Fatalf("remove .gitignore: %v", err)
	}
	before := snapshotTree(t, repo)
	skillBytes := make(map[string]string, len(installed.Skills))
	for _, skill := range installed.Skills {
		skillBytes[skill.Path] = readFileString(t, filepath.Join(repo, filepath.FromSlash(skill.Path)))
	}
	if _, err := committed.LocalPromote(LocalPromoteInput{}); err == nil {
		t.Fatal("pending state accepted promotion without explicit skill consent")
	}
	// Another worktree shares the exclusions of its own copy (T-559).
	copied := filepath.Join(linked, filepath.FromSlash(installed.Skills[0].Path))
	writeFile(t, copied, "mine\n")
	if _, err := committed.LocalPromote(LocalPromoteInput{Apply: true, WithSkills: true}); err == nil || !strings.Contains(err.Error(), copied) {
		t.Fatalf("pending skill promotion = %v, want a refusal that names %s", err, copied)
	}
	if err := os.Remove(copied); err != nil {
		t.Fatal(err)
	}
	preview, err := committed.LocalPromote(LocalPromoteInput{WithSkills: true})
	if err != nil {
		t.Fatalf("preview pending skill promotion: %v", err)
	}
	if preview.Applied || preview.SourceMode != string(StorageCommitted) || preview.TargetMode != string(StorageCommitted) ||
		len(preview.Writes) != 0 || len(preview.Preserved) != 0 || len(preview.Excluded) != 0 {
		t.Fatalf("pending preview = %+v", preview)
	}
	for _, skill := range preview.Skills {
		if skill.Action != "promote" {
			t.Fatalf("pending preview skill = %+v, want promote", skill)
		}
	}
	if got := snapshotTree(t, repo); !reflect.DeepEqual(got, before) {
		t.Fatal("pending preview changed repository bytes")
	}

	applied, err := committed.LocalPromote(LocalPromoteInput{Apply: true, WithSkills: true})
	if err != nil {
		t.Fatalf("apply pending skill promotion: %v", err)
	}
	if validation, err := committed.Validate(); err != nil || validation.Valid || !reflect.DeepEqual(applied.Validation, validation) {
		t.Fatalf("pending promotion reports %+v, but validate says %+v, %v", applied.Validation, validation, err)
	}
	if !applied.Applied || len(applied.RemovedExclusions) == 0 || len(applied.Writes) != 0 || len(applied.Preserved) != 0 {
		t.Fatalf("pending applied result = %+v", applied)
	}
	if _, err := os.Lstat(filepath.Join(repo, ".gitignore")); !os.IsNotExist(err) {
		t.Fatalf("pending skill promotion wrote .gitignore: %v", err)
	}
	for _, removed := range applied.RemovedExclusions {
		if removed == markerRelPath() || removed == localStorageRoot+"/" {
			t.Fatalf("pending promotion removed non-skill exclusion %q", removed)
		}
	}
	for _, skill := range installed.Skills {
		if got := readFileString(t, filepath.Join(repo, filepath.FromSlash(skill.Path))); got != skillBytes[skill.Path] {
			t.Fatalf("pending skill %s bytes changed", skill.Path)
		}
	}
	if _, err := committed.LocalPromote(LocalPromoteInput{WithSkills: true}); err == nil {
		t.Fatal("completed pending skill promotion remained applicable")
	}
}

func TestLocalPromoteWithSkillsReportsAbsentSkills(t *testing.T) {
	t.Parallel()

	repo := t.TempDir()
	initLocalGitRepo(t, repo)
	requireRecoveryDirectoryDurability(t, repo)
	if _, err := newTestService(t, repo, time.Now()).Init(InitInput{Local: true}); err != nil {
		t.Fatalf("init local: %v", err)
	}
	svc, err := NewService(repo)
	if err != nil {
		t.Fatalf("discover local storage: %v", err)
	}
	result, err := svc.LocalPromote(LocalPromoteInput{WithSkills: true})
	if err != nil {
		t.Fatalf("preview no-installed-skill promotion: %v", err)
	}
	for _, skill := range result.Skills {
		if skill.Action != "absent" {
			t.Fatalf("absent skill = %+v", skill)
		}
	}
}

func TestLocalPromoteWithSkillsRefusesOverlappingExternalExclusion(t *testing.T) {
	skipDurableSkillPublication(t)

	t.Parallel()

	repo := t.TempDir()
	initLocalGitRepo(t, repo)
	requireRecoveryDirectoryDurability(t, repo)
	if _, err := newTestService(t, repo, time.Now()).Init(InitInput{Local: true, WithSkills: true, SkillVersion: "v9.9.9"}); err != nil {
		t.Fatalf("init local with skills: %v", err)
	}
	writeFile(t, filepath.Join(repo, ".gitignore"), ".agents/\n")
	svc, err := NewService(repo)
	if err != nil {
		t.Fatalf("discover local storage: %v", err)
	}
	before := snapshotTree(t, repo)
	if _, err := svc.LocalPromote(LocalPromoteInput{WithSkills: true}); err == nil {
		t.Fatal("overlapping external exclusion accepted skill promotion")
	}
	if got := snapshotTree(t, repo); !reflect.DeepEqual(got, before) {
		t.Fatal("refused overlapping exclusion changed repository bytes")
	}
}

func TestLocalPromoteWithSkillsRefusesModifiedStampedSkill(t *testing.T) {
	skipDurableSkillPublication(t)

	t.Parallel()

	repo := t.TempDir()
	initLocalGitRepo(t, repo)
	requireRecoveryDirectoryDurability(t, repo)
	installed, err := newTestService(t, repo, time.Now()).Init(InitInput{Local: true, WithSkills: true, SkillVersion: "v9.9.9"})
	if err != nil {
		t.Fatalf("init local with skills: %v", err)
	}
	path := filepath.Join(repo, filepath.FromSlash(installed.Skills[0].Path))
	writeFile(t, path, readFileString(t, path)+"\nmodified after installation\n")
	svc, err := NewService(repo)
	if err != nil {
		t.Fatalf("discover local storage: %v", err)
	}
	if _, err := svc.LocalPromote(LocalPromoteInput{WithSkills: true}); err == nil {
		t.Fatal("modified stamped skill accepted promotion")
	}
}

func TestLocalPromoteSupportsCustomSemanticPaths(t *testing.T) {
	t.Parallel()

	repo := t.TempDir()
	initLocalGitRepo(t, repo)
	requireRecoveryDirectoryDurability(t, repo)
	if _, err := newTestService(t, repo, time.Now()).Init(InitInput{Local: true}); err != nil {
		t.Fatalf("init local: %v", err)
	}
	localRoot := filepath.Join(repo, ".taskrail", "local")
	for _, move := range [][2]string{{"specs", "product/specs"}, {"planning", "work/planning"}} {
		to := filepath.Join(localRoot, move[1])
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatalf("make custom parent: %v", err)
		}
		if err := os.Rename(filepath.Join(localRoot, move[0]), to); err != nil {
			t.Fatalf("move local %s: %v", move[0], err)
		}
	}
	writeFile(t, filepath.Join(repo, markerRelPath()), "layout_version: 2\nspecs_dir: product/specs\nplanning_dir: work/planning\nstorage_mode: local\nimplementation_review_max_rounds: 1\n")
	statePath := filepath.Join(localRoot, "work", "planning", "STATE.md")
	writeFile(t, statePath, strings.ReplaceAll(readFileString(t, statePath), "specs/v0.1.0.md", "product/specs/v0.1.0.md"))
	local, err := NewService(repo)
	if err != nil {
		t.Fatalf("discover custom local storage: %v", err)
	}
	writeFile(t, filepath.Join(local.paths.ArtifactsDir, "keep.txt"), "keep local\n")
	// The rule of the configured directory is already there, in a file that Git
	// tracks with other content: promotion keeps it and does not refuse.
	ignorePath := filepath.Join(repo, ".gitignore")
	writeFile(t, ignorePath, "staged/\n")
	if _, err := gitCommand(repo, "add", ".gitignore"); err != nil {
		t.Fatalf("stage .gitignore: %v", err)
	}
	ignoreBefore := "staged/\r\nwork/planning/artifacts/\r\n"
	writeFile(t, ignorePath, ignoreBefore)
	// .gitignore sits in the repository root, whose other content is unrelated.
	writeFile(t, filepath.Join(repo, "docs", "a.md"), "linked\n")
	if err := os.Link(filepath.Join(repo, "docs", "a.md"), filepath.Join(repo, "docs", "b.md")); err != nil {
		t.Fatalf("link unrelated file: %v", err)
	}
	result, err := local.LocalPromote(LocalPromoteInput{Apply: true})
	if err != nil {
		t.Fatalf("promote custom paths: %v", err)
	}
	ignoreEntry := LocalPromoteEntry{Path: ".gitignore", Kind: "config"}
	if !slices.Equal(result.Preserved, []LocalPromoteEntry{ignoreEntry}) || slices.Contains(result.Writes, ignoreEntry) {
		t.Fatalf("promotion result = %+v, want .gitignore only in preserved", result)
	}
	if got := readFileString(t, ignorePath); got != ignoreBefore {
		t.Fatalf(".gitignore = %q, want unchanged %q", got, ignoreBefore)
	}
	committed, err := NewService(repo)
	if err != nil {
		t.Fatalf("discover custom committed storage: %v", err)
	}
	if validation, err := committed.Validate(); err != nil || !validation.Valid {
		t.Fatalf("validate custom promotion: %+v, %v", validation, err)
	}
	if _, err := os.Stat(filepath.Join(localRoot, "work", "planning", "artifacts", "keep.txt")); err != nil {
		t.Fatalf("custom local artifact was not preserved: %v", err)
	}
}

func TestLocalPromoteRefusesStagedConfigMarker(t *testing.T) {
	t.Parallel()

	repo := t.TempDir()
	initLocalGitRepo(t, repo)
	requireRecoveryDirectoryDurability(t, repo)
	if _, err := newTestService(t, repo, time.Now()).Init(InitInput{Local: true}); err != nil {
		t.Fatalf("init local: %v", err)
	}
	if _, err := gitCommand(repo, "add", "-f", markerRelPath()); err != nil {
		t.Fatalf("stage local marker: %v", err)
	}
	svc, err := NewService(repo)
	if err != nil {
		t.Fatalf("discover local storage: %v", err)
	}
	if _, err := svc.LocalPromote(LocalPromoteInput{}); err == nil {
		t.Fatal("staged local marker did not refuse promotion")
	}
}

// Without --with-skills, the accepted candidate still hides the installed skills.
func TestRecoveredLocalPromotionValidatesCommittedCandidate(t *testing.T) {
	skipDurableSkillPublication(t)

	repo := t.TempDir()
	initLocalGitRepo(t, repo)
	requireRecoveryDirectoryDurability(t, repo)
	if _, err := newTestService(t, repo, time.Now()).Init(InitInput{Local: true, WithSkills: true, SkillVersion: "v9.9.9"}); err != nil {
		t.Fatalf("init local: %v", err)
	}
	local, err := NewService(repo)
	if err != nil {
		t.Fatalf("discover local storage: %v", err)
	}
	installLocalPromotionValidatedHook(t, func() error { panic("interrupted promotion") })
	func() {
		defer func() { _ = recover() }()
		_, err := local.LocalPromote(LocalPromoteInput{Apply: true})
		t.Errorf("promotion was not interrupted: %v", err)
	}()
	retained, err := NewRecoveryService(repo)
	if err != nil {
		t.Fatalf("discover interrupted promotion: %v", err)
	}
	transactions, err := os.ReadDir(filepath.Join(repo, ".git", "taskrail", "transactions"))
	if err != nil || len(transactions) != 1 {
		t.Fatalf("retained transactions = %v, %v", transactions, err)
	}
	recovered, err := retained.RecoverTransaction(context.Background(), transactions[0].Name(), true)
	if err != nil || recovered.Action != string(durabletx.AcceptCandidate) || !recovered.Validation.Valid {
		t.Fatalf("recover interrupted promotion = %+v, %v", recovered, err)
	}
	if got := gitignoreBytes(t, repo); !strings.Contains(got, "\n/planning/artifacts/\n") {
		t.Fatalf(".gitignore after recovery = %q", got)
	}
}

func TestLocalPromoteRefusesCommittedCollisionAndUnknownLocalEntry(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		prepare func(t *testing.T, svc *Service, repo string)
	}{
		{
			name: "committed destination collision",
			prepare: func(t *testing.T, _ *Service, repo string) {
				writeFile(t, filepath.Join(repo, "planning", "STATE.md"), "adopter state\n")
			},
		},
		{
			name: "unknown local durable entry",
			prepare: func(t *testing.T, _ *Service, repo string) {
				writeFile(t, filepath.Join(repo, ".taskrail", "local", "unexpected", "entry"), "unknown\n")
			},
		},
		{
			name: "dangling .gitignore link",
			prepare: func(t *testing.T, _ *Service, repo string) {
				if runtime.GOOS == "windows" {
					t.Skip("Windows symlinks require privileges this test cannot assume")
				}
				if err := os.Symlink("absent", filepath.Join(repo, ".gitignore")); err != nil {
					t.Fatal(err)
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := t.TempDir()
			initLocalGitRepo(t, repo)
			requireRecoveryDirectoryDurability(t, repo)
			if _, err := newTestService(t, repo, time.Now()).Init(InitInput{Local: true}); err != nil {
				t.Fatalf("init local: %v", err)
			}
			svc, err := NewService(repo)
			if err != nil {
				t.Fatalf("discover local storage: %v", err)
			}
			tc.prepare(t, svc, repo)
			before := snapshotTree(t, repo)
			if _, err := svc.LocalPromote(LocalPromoteInput{}); err == nil {
				t.Fatal("unsafe promotion preview succeeded")
			}
			if after := snapshotTree(t, repo); !reflect.DeepEqual(after, before) {
				t.Fatal("refused promotion changed repository bytes")
			}
		})
	}
}

// Promotion refuses when .gitignore no longer has the bytes the candidate was built
// from, and keeps a file that it only relies on bound for the whole transaction.
func TestLocalPromotionRefusesGitignoreChangedAfterPlanning(t *testing.T) {
	t.Parallel()

	repo := t.TempDir()
	initLocalGitRepo(t, repo)
	requireRecoveryDirectoryDurability(t, repo)
	if _, err := newTestService(t, repo, time.Now()).Init(InitInput{Local: true}); err != nil {
		t.Fatalf("init local: %v", err)
	}
	svc, err := NewService(repo)
	if err != nil {
		t.Fatalf("discover local storage: %v", err)
	}
	ignorePath := filepath.Join(repo, ".gitignore")
	for _, planned := range []string{"node_modules/\n", "/planning/artifacts/\n"} {
		writeFile(t, ignorePath, planned)
		candidate, err := svc.buildLocalPromotionCandidate("", false)
		if err != nil {
			t.Fatalf("plan promotion over %q: %v", planned, err)
		}
		_, consumed, err := svc.localPromotionMembers(candidate)
		if err != nil {
			t.Fatalf("members over %q: %v", planned, err)
		}
		kept := len(candidate.result.Preserved) != 0
		if bound := slices.ContainsFunc(consumed, func(p durabletx.Path) bool { return p.Reported == ".gitignore" }); bound != kept {
			t.Fatalf("over %q: .gitignore consumed = %v, preserved = %v", planned, bound, kept)
		}
		if err := svc.validateLocalPromotionSource(candidate); err != nil {
			t.Fatalf("unchanged %q refused: %v", planned, err)
		}
		writeFile(t, ignorePath, planned+"edited/\n")
		if err := svc.validateLocalPromotionSource(candidate); err == nil {
			t.Fatalf("edit of %q after planning was not noticed", planned)
		}
	}

	// The transaction cannot bind a hard-linked file, so one that needs no write
	// stays out of it, and one that does is refused while planning.
	if err := os.Link(ignorePath, filepath.Join(repo, "linked")); err != nil {
		t.Fatalf("link .gitignore: %v", err)
	}
	candidate, err := svc.buildLocalPromotionCandidate("", false)
	if err != nil || len(candidate.result.Preserved) != 1 || candidate.ignore.bindable {
		t.Fatalf("plan over a linked .gitignore with the rule = %+v, %v", candidate.result, err)
	}
	writeFile(t, ignorePath, "node_modules/\n")
	if _, err := svc.buildLocalPromotionCandidate("", false); MachineFailureFor(err).Code != MachineCodePathBlocked {
		t.Fatalf("plan over a linked .gitignore without the rule = %v, want %s", err, MachineCodePathBlocked)
	}
}
