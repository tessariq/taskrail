package taskrail

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The upgrade refreshed only skills that existed, so the ones that are new since v0.4.0
// were missing afterwards without a message (T-619).
func TestLayout2UpgradeInstallsNewSkills(t *testing.T) {
	t.Parallel()
	const installed = ".claude/skills/autonomous-task/SKILL.md"
	upgrade := InitInput{
		Apply: true, ConfirmQuiescent: true, DropContinuationNotes: true,
		WithSkills: true, ForceSkills: true, SkillVersion: "v9.9.9",
	}
	seed := func(t *testing.T) string {
		t.Helper()
		repo := seedLayout1Repo(t)
		requireRecoveryDirectoryDurability(t, repo)
		stale, err := localSkillStampPackaged("autonomous-task/SKILL.md", "v0.4.9")
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(repo, filepath.FromSlash(installed)), string(stale))
		return repo
	}
	assertInstalled := func(t *testing.T, repo string, roots ...string) {
		t.Helper()
		files, err := packagedSkillFiles()
		if err != nil {
			t.Fatal(err)
		}
		var want []string
		for _, root := range roots {
			for _, file := range files {
				want = append(want, path.Join(root, file))
			}
		}
		var got []string
		for name, content := range snapshotTree(t, repo) {
			name = filepath.ToSlash(name)
			if !strings.HasPrefix(name, ".agents/") && !strings.HasPrefix(name, ".claude/") {
				continue
			}
			got = append(got, name)
			if path.Base(name) == "SKILL.md" && !strings.Contains(content, "v9.9.9") {
				t.Errorf("%s does not carry the version of the upgrade", name)
			}
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("skills after the upgrade = %v, want %v", got, want)
		}
	}

	t.Run("only in the assistant directory in use", func(t *testing.T) {
		t.Parallel()
		repo := seed(t)
		preview, err := layout1Service(t, repo).Init(InitInput{})
		if err != nil {
			t.Fatal(err)
		}
		for _, skill := range preview.Skills {
			want := writeActionCreate
			if skill.Path == installed {
				want = writeActionRefresh
			}
			if skill.Action != want {
				t.Errorf("preview reports %+v, want %s", skill, want)
			}
		}
		if !slices.IsSortedFunc(preview.Skills, func(a, b InitSkill) int { return strings.Compare(a.Path, b.Path) }) {
			t.Errorf("preview does not report the skills in path order: %+v", preview.Skills)
		}
		applied, err := layout1Service(t, repo).Init(upgrade)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(applied.Skills, preview.Skills) {
			t.Fatalf("applied skills = %+v, preview = %+v", applied.Skills, preview.Skills)
		}
		if got := len(applied.SkillInstall.Written); got != len(preview.Skills)-1 {
			t.Fatalf("reported %d installed files, want %d", got, len(preview.Skills)-1)
		}
		assertInstalled(t, repo, ".claude/skills")
	})

	t.Run("in both directories if neither has skills", func(t *testing.T) {
		t.Parallel()
		repo := seedLayout1Repo(t)
		requireRecoveryDirectoryDurability(t, repo)
		in := upgrade
		in.ForceSkills = false
		if _, err := layout1Service(t, repo).Init(in); err != nil {
			t.Fatal(err)
		}
		assertInstalled(t, repo, ".agents/skills", ".claude/skills")
	})

	t.Run("not over a file or through a link of the user", func(t *testing.T) {
		t.Parallel()
		repo := seed(t)
		obstacle := filepath.Join(repo, ".claude", "skills", "taskrail-loop")
		linkDirectory(t, obstacle, t.TempDir())
		_, err := layout1Service(t, repo).Init(InitInput{})
		assertSkillLinkRefusal(t, err, ".claude/skills/taskrail-loop")
		if err := os.Remove(obstacle); err != nil {
			t.Fatal(err)
		}
		writeFile(t, obstacle, "own file\n")
		before := treeDigest(t, repo)
		for _, in := range []InitInput{{}, upgrade} {
			_, err := layout1Service(t, repo).Init(in)
			if err == nil || MachineFailureFor(err).Code != MachineCodePathBlocked || !strings.Contains(err.Error(), ".claude/skills/taskrail-loop") {
				t.Fatalf("error = %v, want %s that names the file", err, MachineCodePathBlocked)
			}
		}
		if treeDigest(t, repo) != before {
			t.Fatal("refused upgrade changed the repository")
		}
	})
}
