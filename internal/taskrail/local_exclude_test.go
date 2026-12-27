package taskrail

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Only a block that Taskrail wrote may carry a new plan; anything else can be a rule
// of the user, or no longer hide the plan of another worktree (T-533).
func TestLocalExcludeCandidateReusesOnlyTaskrailBlocks(t *testing.T) {
	t.Parallel()

	const (
		begin  = "# taskrail local planning begin\n"
		end    = "# taskrail local planning end\n"
		plan   = ".taskrail/config.yml\n.taskrail/local/\n"
		narrow = ".taskrail/local/planning/artifacts/\n.taskrail/local/runtime/\n"
		skills = ".agents/skills/autonomous-task\n.claude/skills/autonomous-task\n"
	)
	for _, test := range []struct {
		name, original string
		want           string // empty when refused
	}{
		{"no block", "*.log", "*.log\n" + begin + plan + end},
		{"plan", "*.log\n" + begin + plan + end + "*.tmp\n", "*.log\n" + begin + plan + end + "*.tmp\n"},
		{"plan with CRLF", strings.ReplaceAll(begin+plan+end, "\n", "\r\n"), strings.ReplaceAll(begin+plan+end, "\n", "\r\n")},
		{"plan with skills", begin + plan + skills + end, begin + plan + skills + end},
		{"promoted", "*.log\n" + begin + narrow + end + "*.tmp\n", "*.log\n" + begin + plan + end + "*.tmp\n"},
		{"promoted with skills", begin + skills + narrow + end, begin + plan + skills + end},
		{"empty block", begin + end, ""},
		{"line removed", begin + ".taskrail/local/\n" + end, ""},
		{"line added", begin + plan + "notes/\n" + end, ""},
		{"line indented", begin + ".taskrail/config.yml\n .taskrail/local/\n" + end, ""},
		{"skill of the user", begin + plan + ".claude/skills/mine\n" + end, ""},
		{"skill twice", begin + plan + skills + skills + end, ""},
		{"block twice", begin + plan + end + begin + plan + end, ""},
		{"no end", begin + plan, ""},
		{"no begin", plan + end, ""},
		{"entry of the user", ".taskrail/local/\n", ""},
		{"entry of the user beside the block", begin + plan + end + "/.taskrail/local\n", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := localExcludeCandidate([]byte(test.original))
			if refused := err != nil; refused != (test.want == "") || string(got) != test.want {
				t.Errorf("candidate = %q, %v; want %q", got, err, test.want)
			}
		})
	}
}

func TestInitLocalWithSkillsPublishesSkillsAndExclusions(t *testing.T) {
	skipDurableSkillPublication(t)

	t.Parallel()

	repo := t.TempDir()
	initLocalGitRepo(t, repo)
	requireRecoveryDirectoryDurability(t, repo)
	svc := newTestService(t, repo, time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC))

	result, err := svc.Init(InitInput{Local: true, WithSkills: true, SkillVersion: "v9.9.9"})
	if err != nil {
		t.Fatalf("init local with skills: %v", err)
	}
	files, err := packagedSkillFiles()
	if err != nil {
		t.Fatalf("packaged skill files: %v", err)
	}
	assertSkillInventory(t, result.Skills, len(files)*len(shippableSkillTargets), writeActionCreate)
	names, err := packagedSkillNames()
	if err != nil {
		t.Fatalf("packaged skill names: %v", err)
	}
	if got, want := len(result.SkillExclusions), len(names)*len(shippableSkillTargets); got != want {
		t.Fatalf("skill exclusions = %d, want %d", got, want)
	}
	for _, skill := range result.Skills {
		data, readErr := os.ReadFile(filepath.Join(repo, filepath.FromSlash(skill.Path)))
		if readErr != nil {
			t.Fatalf("read installed skill %s: %v", skill.Path, readErr)
		}
		version, versionErr := skillVersionOf(data)
		if versionErr != nil || version != "v9.9.9" {
			t.Fatalf("installed skill %s version = %q, %v", skill.Path, version, versionErr)
		}
	}
	exclude, err := os.ReadFile(filepath.Join(repo, ".git", "info", "exclude"))
	if err != nil {
		t.Fatalf("read exclusion: %v", err)
	}
	managed, _ := splitLocalExclusions(string(exclude))
	for _, exclusion := range result.SkillExclusions {
		if exclusion.Action != writeActionCreate || !managed[exclusion.Path] {
			t.Fatalf("skill exclusion = %+v, managed = %v", exclusion, managed[exclusion.Path])
		}
	}
	if output := gitOutput(t, repo, "status", "--porcelain"); output != "" {
		t.Fatalf("git status = %q, want clean", output)
	}

	runLocalGit(t, repo, "clean", "-fdxq")
	result, err = newTestService(t, repo, time.Now()).Init(InitInput{Local: true, WithSkills: true, SkillVersion: "v9.9.9"})
	if err != nil {
		t.Fatalf("init local with skills after git clean: %v", err)
	}
	if got := result.SkillExclusions[0].Action; got != writeActionPreserve {
		t.Errorf("kept skill exclusion reported as %s", got)
	}
	if got := readFileString(t, filepath.Join(repo, ".git", "info", "exclude")); got != string(exclude) {
		t.Errorf("second init changed the exclusion:\n%s", got)
	}
}

func TestInitLocalBesideLeftoverExclusion(t *testing.T) {
	t.Parallel()

	const negated = "!.taskrail/config.yml\n"
	for _, test := range []struct {
		name    string
		prepare func(t *testing.T, main string)
		skills  bool
		refusal string // empty when the plan of the linked worktree starts
	}{
		{"plan in the main worktree", func(*testing.T, string) {}, false, ""},
		{"promoted and committed", func(t *testing.T, main string) {
			t.Helper()
			promoteLocalPlan(t, main)
			runLocalGit(t, main, "add", ".")
			runLocalGit(t, main, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-qm", "plan")
		}, false, ""},
		{"promoted but not committed", promoteLocalPlan, false, "commit it first"},
		{"promoted in a main worktree that Git does not locate", func(t *testing.T, main string) {
			t.Helper()
			promoteLocalPlan(t, main)
			runLocalGit(t, main, "init", "--quiet", "--separate-git-dir", filepath.Join(t.TempDir(), "separate"))
		}, false, "no worktree to check"},
		{"uncommitted skill that the new plan would install", func(t *testing.T, main string) {
			t.Helper()
			writeFile(t, filepath.Join(main, ".claude", "skills", "autonomous-task", "SKILL.md"), "mine\n")
		}, true, "commit it first"},
		{"skill of a local plan that its user stopped excluding", writeStampedSkill, true, "commit it first"},
		{"block has no effect", func(t *testing.T, main string) {
			t.Helper()
			appendLocalExclude(t, main, negated)
		}, false, "not effectively ignored"},
		{"widened block has no effect", func(t *testing.T, main string) {
			t.Helper()
			promoteLocalPlan(t, main)
			runLocalGit(t, main, "add", ".")
			appendLocalExclude(t, main, negated)
		}, false, "not effectively ignored"},
		{"changed block", func(t *testing.T, main string) {
			t.Helper()
			appendLocalExclude(t, main, ".taskrail/local/\n")
		}, false, "info/exclude"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			main := t.TempDir()
			initLocalGitRepo(t, main)
			requireRecoveryDirectoryDurability(t, main)
			runLocalGit(t, main, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "--allow-empty", "-qm", "initial")
			if _, err := newTestService(t, main, time.Now()).Init(InitInput{Local: true}); err != nil {
				t.Fatal(err)
			}
			test.prepare(t, main)
			// Inside the main worktree, where agent tools put them (T-542).
			linked := filepath.Join(main, ".worktrees", "linked")
			runLocalGit(t, main, "worktree", "add", "--quiet", "--detach", linked, "HEAD")
			if _, err := os.Stat(markerPath(linked)); err == nil {
				runLocalGit(t, linked, "checkout", "--quiet", "--detach", "HEAD~1")
			}
			excludePath := filepath.FromSlash(gitOutput(t, linked, "rev-parse", "--path-format=absolute", "--git-path", "info/exclude"))
			before, mainStatus := readFileString(t, excludePath), gitOutput(t, main, "status", "--porcelain")

			svc, err := NewService(linked)
			if err != nil {
				t.Fatal(err)
			}
			if advice := svc.RequireInitialized(); test.name == "promoted but not committed" && !strings.Contains(advice.Error(), test.refusal) {
				t.Errorf("read-only commands advise a start that is refused: %v", advice)
			}
			info, err := os.Stat(excludePath)
			if err != nil {
				t.Fatal(err)
			}
			_, err = svc.Init(InitInput{Local: true, WithSkills: test.skills, SkillVersion: "v9.9.9"})
			if got := gitOutput(t, main, "status", "--porcelain"); got != mainStatus {
				t.Errorf("main worktree status = %q, was %q", got, mainStatus)
			}
			if got := gitOutput(t, linked, "status", "--porcelain"); got != "" {
				t.Errorf("linked worktree status = %q", got)
			}
			if test.refusal != "" {
				if err == nil || !strings.Contains(filepath.ToSlash(err.Error()), test.refusal) {
					t.Errorf("init = %v, want a refusal with %q", err, test.refusal)
				}
				if got := readFileString(t, excludePath); got != before {
					t.Errorf("refused init changed the exclusion:\n%s", got)
				}
				if _, err := os.Stat(filepath.Join(linked, taskrailConfigDir)); !os.IsNotExist(err) {
					t.Errorf("refused init left a scaffold: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, root := range []string{main, linked} {
				svc, err := NewService(root)
				if err != nil {
					t.Fatal(err)
				}
				if validation, err := svc.Validate(); err != nil || !validation.Valid {
					t.Errorf("validate %s = %+v, %v", root, validation, err)
				}
			}
			after := readFileString(t, excludePath)
			if got := strings.Count(after, localExcludeBegin); got != 1 {
				t.Errorf("exclusion has %d blocks", got)
			}
			if after != before {
				return
			}
			// A published member would be a new file, and a rollback could restore it.
			if now, err := os.Stat(excludePath); err != nil || !os.SameFile(info, now) {
				t.Errorf("init rewrote a block that it only needed to read: %v", err)
			}
			mainSvc, err := NewService(main)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := mainSvc.LocalPromote(LocalPromoteInput{Apply: true}); err == nil || !strings.Contains(err.Error(), "local plan of another worktree") {
				t.Errorf("promotion beside the plan of a linked worktree = %v", err)
			}
		})
	}
}

// Without a block, only a file that would really disappear stops the first local plan;
// a worktree that cannot be checked does not (T-534).
func TestFirstLocalPlanKeepsCommittedMarkerElsewhereVisible(t *testing.T) {
	t.Parallel()

	marker := func(mode string) func(*testing.T, string) {
		return func(t *testing.T, main string) {
			t.Helper()
			writeFile(t, markerPath(main), layout2Marker(mode, "specs", "planning"))
		}
	}
	for _, test := range []struct {
		name    string
		prepare func(t *testing.T, main string)
		refused bool
		skills  bool
	}{
		{"uncommitted marker", marker("committed"), true, false},
		{"local plan whose block was removed", func(t *testing.T, main string) {
			t.Helper()
			marker("local")(t, main)
			writeFile(t, filepath.Join(main, ".taskrail", "local", "planning", "STATE.md"), "state\n")
		}, false, false},
		{"local plan with skills whose block was removed", func(t *testing.T, main string) {
			t.Helper()
			skipDurableSkillPublication(t)
			marker("local")(t, main)
			writeStampedSkill(t, main)
		}, false, true},
		{"uncommitted marker in a submodule", func(t *testing.T, main string) {
			t.Helper()
			marker("committed")(t, main)
			// What Git sets up for a submodule.
			separate := filepath.Join(t.TempDir(), "separate")
			runLocalGit(t, main, "init", "--quiet", "--separate-git-dir", separate)
			runLocalGit(t, main, "config", "core.worktree", main)
		}, true, false},
		{"uncommitted marker in a core.worktree without .git", func(t *testing.T, main string) {
			t.Helper()
			files := t.TempDir()
			marker("committed")(t, files)
			runLocalGit(t, main, "config", "core.worktree", files)
		}, true, false},
		{"main worktree that Git does not locate", func(t *testing.T, main string) {
			t.Helper()
			runLocalGit(t, main, "init", "--quiet", "--separate-git-dir", filepath.Join(t.TempDir(), "separate"))
		}, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			main, linked := t.TempDir(), filepath.Join(t.TempDir(), "linked")
			initLocalGitRepo(t, main)
			requireRecoveryDirectoryDurability(t, main)
			runLocalGit(t, main, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "--allow-empty", "-qm", "initial")
			test.prepare(t, main)
			runLocalGit(t, main, "worktree", "add", "--quiet", "--detach", linked)

			svc, err := NewService(linked)
			if err != nil {
				t.Fatal(err)
			}
			advice := svc.RequireInitialized()
			if advice == nil || strings.Contains(advice.Error(), "commit it first") != test.refused {
				t.Errorf("advice = %v", advice)
			}
			_, err = svc.Init(InitInput{Local: true, WithSkills: test.skills, SkillVersion: "v9.9.9"})
			refused := err != nil && strings.Contains(err.Error(), "commit it first")
			if refused != test.refused || err != nil && !refused {
				t.Errorf("init --local = %v, want refused %v", err, test.refused)
			}
		})
	}
}

// A bare repository has no files to hide, and a Git hook exports the paths of its own
// worktree, which say nothing about the files of the others.
func TestInitLocalChecksOtherWorktreesFromHookInBareRepository(t *testing.T) {
	seed, project := t.TempDir(), t.TempDir()
	common, one, two, three := filepath.Join(project, ".git"), filepath.Join(project, "one"), filepath.Join(project, "two"), filepath.Join(project, "three")
	initLocalGitRepo(t, seed)
	runLocalGit(t, seed, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "--allow-empty", "-qm", "initial")
	runLocalGit(t, project, "clone", "--quiet", "--bare", seed, common)
	requireRecoveryDirectoryDurability(t, project)
	for _, linked := range []string{one, two, three} {
		runLocalGit(t, project, "worktree", "add", "--quiet", "--detach", linked)
	}
	head := gitOutput(t, three, "rev-parse", "HEAD")
	runLocalGit(t, two, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "--allow-empty", "-qm", "two")
	writeFile(t, markerPath(two), "committed\n")
	writeFile(t, filepath.Join(two, ".claude", "skills", "autonomous-task", "SKILL.md"), "committed\n")
	runLocalGit(t, two, "add", ".")
	writeFile(t, filepath.Join(common, "info", "exclude"),
		localExcludeBegin+"\n.taskrail/local/planning/artifacts/\n.taskrail/local/runtime/\n"+localExcludeEnd+"\n")
	gitDir := gitOutput(t, one, "rev-parse", "--absolute-git-dir")
	t.Setenv("GIT_DIR", gitDir)
	t.Setenv("GIT_INDEX_FILE", gitDir+"/index")

	if _, err := newTestService(t, one, time.Now()).Init(InitInput{Local: true}); err != nil {
		t.Fatal(err)
	}

	// A commit hook of a worktree with a new plan enters one without a plan (T-542).
	gitDir = gitOutput(t, common, "--git-dir=worktrees/two", "rev-parse", "--absolute-git-dir")
	t.Setenv("GIT_DIR", gitDir)
	t.Setenv("GIT_INDEX_FILE", gitDir+"/index")
	svc := newTestService(t, three, time.Now())
	if err := svc.RequireInitialized(); err == nil || !strings.Contains(err.Error(), "run taskrail init --local") {
		t.Errorf("advice in the hook of another worktree = %v", err)
	}
	// Publishing skills is slow, so the short lane starts without them.
	if _, err := svc.Init(InitInput{Local: true, WithSkills: !testing.Short(), SkillVersion: "v9.9.9"}); err != nil {
		t.Fatal(err)
	}
	local := newTestService(t, three, time.Now())
	if origin, _, err := local.readLocalOrigin(); err != nil || origin.Head == nil || *origin.Head != head {
		t.Errorf("origin = %+v, %v, want HEAD %s", origin, err, head)
	}
}

func TestLocalSkillExclusionCandidateRefusesRuleWithoutEffect(t *testing.T) {
	t.Parallel()

	for _, effective := range []bool{true, false} {
		_, err := localSkillExclusionCandidate(nil, localSkillPlan{Exclusions: []localSkillExclusion{
			{Path: ".claude/skills/autonomous-task", Ownership: localSkillExclusionManaged, Effective: effective},
		}})
		if (err == nil) != effective {
			t.Errorf("effective %v: %v", effective, err)
		}
	}
}

func promoteLocalPlan(t *testing.T, repo string) {
	t.Helper()
	svc, err := NewService(repo)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LocalPromote(LocalPromoteInput{Apply: true}); err != nil {
		t.Fatal(err)
	}
}

func writeStampedSkill(t *testing.T, repo string) {
	t.Helper()
	skill, err := localSkillStampPackaged("autonomous-task/SKILL.md", "v9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, ".claude", "skills", "autonomous-task", "SKILL.md"), string(skill))
}

func appendLocalExclude(t *testing.T, repo, lines string) {
	t.Helper()
	exclude := filepath.Join(repo, ".git", "info", "exclude")
	writeFile(t, exclude, readFileString(t, exclude)+lines)
}
