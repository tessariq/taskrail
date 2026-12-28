package taskrail

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// linkDirectory uses a junction on Windows, which needs no special rights and which Go
// does not report as a symlink.
func linkDirectory(t *testing.T, link, target string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		if output, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Fatalf("mklink /J %s %s: %v\n%s", link, target, err, output)
		}
	} else if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func assertSkillLinkRefusal(t *testing.T, err error, link string) {
	t.Helper()
	if err == nil || MachineFailureFor(err).Code != MachineCodePathBlocked || !strings.Contains(err.Error(), `"`+link+`" links to `) {
		t.Fatalf("error = %v, want %s that names the link %s", err, MachineCodePathBlocked, link)
	}
}

// followSkillLinkSteps does what the refusal says around the repeated command.
func followSkillLinkSteps(t *testing.T, link, target string, run func()) {
	t.Helper()
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(link, os.DirFS(target)); err != nil {
		t.Fatal(err)
	}
	run()
	if err := os.RemoveAll(target); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(link, target); err != nil {
		t.Fatal(err)
	}
	linkDirectory(t, link, target)
}

func assertStampedThroughLink(t *testing.T, link, version string) {
	t.Helper()
	if entry, err := os.Lstat(link); err != nil || entry.IsDir() {
		t.Fatalf("%s is not a link: %v", link, err)
	}
	if skill := readFileString(t, filepath.Join(link, "autonomous-task", "SKILL.md")); !strings.Contains(skill, version) {
		t.Fatalf("the skill behind %s is not from %s:\n%.200s", link, version, skill)
	}
}

// A fresh init used to write through some links and to fail halfway at others (T-595).
func TestInitWithSkillsRefusesALinkBeforeAnyWrite(t *testing.T) {
	for _, link := range []string{".claude", ".claude/skills", ".agents/skills", ".agents/skills/autonomous-task"} {
		t.Run(link, func(t *testing.T) {
			repo, target := initGitRepo(t), t.TempDir()
			linkDirectory(t, filepath.Join(repo, filepath.FromSlash(link)), target)
			svc := layout1Service(t, repo)
			_, err := svc.Init(InitInput{WithSkills: true, SkillVersion: "v9.9.9"})
			assertSkillLinkRefusal(t, err, link)
			if exists(filepath.Join(repo, "planning")) || exists(filepath.Join(repo, taskrailConfigDir, taskrailConfigFile)) {
				t.Fatal("the refused init wrote a layout")
			}
			if written, err := os.ReadDir(target); err != nil || len(written) != 0 {
				t.Fatalf("the refused init wrote %v behind the link: %v", written, err)
			}
			if _, err := svc.Init(InitInput{}); err != nil {
				t.Fatalf("init without skills beside a link: %v", err)
			}
		})
	}
}

// The steps replace links from the last to the first and restore them the other way, or
// restoring one would remove another.
func TestSkillLinkRefusalListsALinkBeforeTheOneItLeadsTo(t *testing.T) {
	for _, outer := range []string{".agents", ".claude"} {
		repo := initGitRepo(t)
		inner := map[string]string{".agents": ".claude", ".claude": ".agents"}[outer]
		linkDirectory(t, filepath.Join(repo, inner, "skills"), t.TempDir())
		linkDirectory(t, filepath.Join(repo, outer), filepath.Join(repo, inner))
		_, err := layout1Service(t, repo).Init(InitInput{WithSkills: true, SkillVersion: "v9.9.9"})
		assertSkillLinkRefusal(t, err, outer)
		assertSkillLinkRefusal(t, err, inner+"/skills")
		if strings.Index(err.Error(), `"`+outer+`" links`) > strings.Index(err.Error(), `"`+inner+`/skills" links`) {
			t.Errorf("%s leads to %s/skills but is listed after it: %v", outer, inner, err)
		}
	}
}

// Git checks a link out as a file where links are switched off.
func TestInitWithSkillsNamesAFileInPlaceOfADirectory(t *testing.T) {
	repo := initGitRepo(t)
	writeFile(t, filepath.Join(repo, ".claude"), ".agents")
	// Makes init a preview, which must not promise what the apply refuses.
	writeFile(t, filepath.Join(repo, "notes", "idea.md"), "idea\n")
	svc := layout1Service(t, repo)
	_, err := svc.Init(InitInput{WithSkills: true, SkillVersion: "v9.9.9"})
	if err == nil || MachineFailureFor(err).Code != MachineCodePathBlocked || !strings.Contains(err.Error(), `".claude" is not a directory`) {
		t.Fatalf("error = %v, want %s that names the file", err, MachineCodePathBlocked)
	}
	if _, err := svc.Init(InitInput{Apply: true}); err != nil {
		t.Fatalf("init without skills beside the file: %v", err)
	}
}

func TestUpgradeBesideALinkedSkillDirectory(t *testing.T) {
	repo, target := seedLayout1Repo(t), t.TempDir()
	requireRecoveryDirectoryDurability(t, repo)
	link := filepath.Join(repo, ".claude", "skills")
	linkDirectory(t, link, target)
	writeFile(t, filepath.Join(repo, ".agents"), "a file in place of a directory without skills")
	upgrade := InitInput{
		Apply: true, ConfirmQuiescent: true, DropContinuationNotes: true,
		WithSkills: true, ForceSkills: true, SkillVersion: "v9.9.9",
	}
	if _, err := layout1Service(t, repo).Init(InitInput{}); err != nil {
		t.Fatalf("preview beside a link without skills: %v", err)
	}
	stale, err := localSkillStampPackaged("autonomous-task/SKILL.md", "v0.4.9")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(target, "autonomous-task", "SKILL.md"), string(stale))

	_, err = layout1Service(t, repo).Init(InitInput{})
	assertSkillLinkRefusal(t, err, ".claude/skills")
	_, err = layout1Service(t, repo).Init(upgrade)
	assertSkillLinkRefusal(t, err, ".claude/skills")

	followSkillLinkSteps(t, link, target, func() {
		if _, err := layout1Service(t, repo).Init(upgrade); err != nil {
			t.Fatalf("upgrade after the printed steps: %v", err)
		}
	})
	assertStampedThroughLink(t, link, "v9.9.9")

	svc := layout1Service(t, repo)
	if validation, err := svc.Validate(); err != nil || !validation.Valid {
		t.Fatalf("validate beside the restored link = %+v, %v", validation, err)
	}
	_, err = svc.Init(InitInput{WithSkills: true, ForceSkills: true, SkillVersion: "v9.9.10"})
	assertSkillLinkRefusal(t, err, ".claude/skills")
}

// Local storage never creates a skill in a forced refresh, so the steps must bring the
// copies, and Git refuses to look behind a link.
func TestLocalSkillsBesideALink(t *testing.T) {
	repo := t.TempDir()
	requireRecoveryDirectoryDurability(t, repo)
	initLocalGitRepo(t, repo)
	link, target := filepath.Join(repo, ".claude", "skills"), filepath.Join(repo, ".agents", "skills")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	linkDirectory(t, link, target)
	fresh := InitInput{Local: true, WithSkills: true, SkillVersion: "v9.9.9"}
	_, err := layout1Service(t, repo).Init(fresh)
	assertSkillLinkRefusal(t, err, ".claude/skills")
	if exists(filepath.Join(repo, taskrailConfigDir)) {
		t.Fatal("the refused local init wrote its storage")
	}
	followSkillLinkSteps(t, link, target, func() {
		if _, err := layout1Service(t, repo).Init(fresh); err != nil {
			t.Fatalf("local init after the printed steps: %v", err)
		}
	})
	assertStampedThroughLink(t, link, "v9.9.9")

	refresh := InitInput{WithSkills: true, ForceSkills: true, SkillVersion: "v9.9.10"}
	_, err = layout1Service(t, repo).Init(refresh)
	assertSkillLinkRefusal(t, err, ".claude/skills")
	_, err = layout1Service(t, repo).LocalPromote(LocalPromoteInput{WithSkills: true})
	assertSkillLinkRefusal(t, err, ".claude/skills")
	followSkillLinkSteps(t, link, target, func() {
		if _, err := layout1Service(t, repo).Init(refresh); err != nil {
			t.Fatalf("refresh after the printed steps: %v", err)
		}
	})
	assertStampedThroughLink(t, link, "v9.9.10")
}

// Users restore the link after the steps, so a repeated init must not refuse for nothing.
func TestInitWithCurrentSkillsBehindALink(t *testing.T) {
	repo, target := initGitRepo(t), filepath.Join(t.TempDir(), "skills")
	install := InitInput{WithSkills: true, SkillVersion: "v9.9.9"}
	if _, err := layout1Service(t, repo).Init(install); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(repo, ".claude", "skills")
	if err := os.CopyFS(target, os.DirFS(link)); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(link); err != nil {
		t.Fatal(err)
	}
	linkDirectory(t, link, target)
	if _, err := layout1Service(t, repo).Init(install); err != nil {
		t.Fatalf("init with current skills behind a link: %v", err)
	}
}

// Git owns a tracked skill, so a promotion leaves it alone, also if it is a link to a file.
func TestLocalPromoteBesideATrackedLinkedSkillFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a link to a file needs special rights on Windows")
	}
	repo := realGitRepo(t)
	requireRecoveryDirectoryDurability(t, repo)
	skill := filepath.Join(repo, ".agents", "skills", "autonomous-task")
	if err := os.MkdirAll(skill, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../../README.md", filepath.Join(skill, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-m", "linked skill")
	if _, err := layout1Service(t, repo).Init(InitInput{Local: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := layout1Service(t, repo).LocalPromote(LocalPromoteInput{}); err != nil {
		t.Fatalf("promotion beside a tracked link: %v", err)
	}
}
