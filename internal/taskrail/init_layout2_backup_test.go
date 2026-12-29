package taskrail

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tessariq/taskrail/internal/durabletx"
)

// The layout 2 upgrade must never destroy an edited skill (T-512). This test
// installs a package-global hook, so it cannot run in parallel.
func TestLayout2UpgradeBacksUpOnlyEditedSkills(t *testing.T) {
	repo := seedLayout1Repo(t)
	requireRecoveryDirectoryDurability(t, repo)
	install := func(file, content string) {
		t.Helper()
		writeFile(t, filepath.Join(repo, filepath.FromSlash(file)), content)
	}
	const (
		skill     = ".agents/skills/autonomous-task/SKILL.md"
		unedited  = ".claude/skills/autonomous-task/SKILL.md"
		restamped = ".agents/skills/autonomous-backlog/SKILL.md"
		reference = ".claude/skills/taskrail-sdd-handoff/references/openspec.md"
		stamp     = ".bak.20260817T120000Z"
	)
	released := readFileString(t, filepath.Join("testdata", "v0.4.0-skills", "autonomous-task", "SKILL.md"))
	stamped := func(rel string) string {
		t.Helper()
		data, err := localSkillStampPackaged(rel, "v0.4.9")
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	want := map[string]string{
		skill + stamp:     released + "skill edit\n",
		reference + stamp: stamped("taskrail-sdd-handoff/references/openspec.md") + "reference edit\n",
	}
	install(skill, want[skill+stamp])
	install(reference, want[reference+stamp])
	// As `go install` stamps it and Git checks it out on Windows.
	install(unedited, strings.ReplaceAll(strings.Replace(released, "v0.4.0", "0.0.0-dev", 1), "\n", "\r\n"))
	install(restamped, stamped("autonomous-backlog/SKILL.md"))

	upgrade := func() (InitResult, error) {
		return layout1Service(t, repo).Init(InitInput{
			Apply: true, ConfirmQuiescent: true, DropContinuationNotes: true,
			WithSkills: true, ForceSkills: true, SkillVersion: "v9.9.9",
		})
	}
	before := snapshotTree(t, repo)

	t.Run("unwritable backup", func(t *testing.T) {
		requireReadOnlyDirBlocksWrites(t, filepath.Dir(filepath.Join(repo, filepath.FromSlash(reference))))
		edited := filepath.Join(repo, filepath.FromSlash(skill))
		original, err := os.Stat(edited)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := upgrade(); !errors.Is(err, fs.ErrPermission) {
			t.Fatalf("upgrade without a writable backup = %v, want a permission error", err)
		}
		// Rollback would restore the bytes too; the unchanged time shows that no
		// skill is replaced before every backup exists.
		after, err := os.Stat(edited)
		if err != nil || !after.ModTime().Equal(original.ModTime()) {
			t.Fatalf("upgrade replaced a skill before all backups existed: %v", err)
		}
		if !maps.Equal(snapshotTree(t, repo), before) {
			t.Fatal("refused upgrade changed the repository or left a partial backup set")
		}
	})

	t.Run("late failure", func(t *testing.T) {
		passes := 0
		installMigrationValidatedHook(t, func() error {
			if passes++; passes < 2 {
				return nil
			}
			return errors.New("post-publication failure")
		})
		if _, err := upgrade(); err == nil {
			t.Fatal("upgrade ignored the post-publication failure")
		}
		if !maps.Equal(snapshotTree(t, repo), before) {
			t.Fatal("rolled-back upgrade changed the repository or left backups")
		}
	})

	// A skill saved after classification, or a file that appears at the path of a
	// backup or of a new skill, would be replaced without a copy, so the transaction
	// must refuse all of them.
	t.Run("change after classification", func(t *testing.T) {
		candidate, err := buildLayout2MigrationCandidate(repo)
		if err != nil {
			t.Fatal(err)
		}
		if err := candidate.addNewSkills(repo, true); err != nil {
			t.Fatal(err)
		}
		request, _, err := layout1Service(t, repo).migrationTransaction(InitInput{SkillVersion: "v9.9.9"}, candidate, recoverFixtureID)
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{skill, skill + stamp, ".agents/skills/taskrail-loop/SKILL.md"} {
			i := slices.IndexFunc(request.Members, func(member durabletx.Member) bool { return member.Reported == path })
			if i < 0 {
				t.Fatalf("transaction does not write %s", path)
			}
			recorded := durabletx.Evidence{Reported: path, CandidateSHA256: digestOf(request.Members[i].Content), OriginalSHA256: digestOf([]byte("later"))}
			if err := request.Validate([]durabletx.Evidence{recorded}); err == nil {
				t.Fatalf("upgrade would replace later content of %s", path)
			}
		}
	})

	result, err := upgrade()
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	if got := result.SkillInstall.BackedUp; !slices.Equal(got, slices.Sorted(maps.Keys(want))) {
		t.Fatalf("backed up %v, want exactly the edited skills", got)
	}
	requireBackupWrites(t, result)
	for backup, content := range want {
		if got := readFileString(t, filepath.Join(repo, filepath.FromSlash(backup))); got != content {
			t.Fatalf("backup %s = %q, want the edited bytes", backup, got)
		}
	}
	assertMigratedToLayout2(t, repo)
}
