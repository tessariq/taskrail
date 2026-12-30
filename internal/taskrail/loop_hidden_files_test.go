package taskrail

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// T-615: only a rule that no commit contains and that is new may stop a loop. Agents
// and their tools write ignored files all the time.
func TestLoopFindsNewFilesHiddenByUncommittedRules(t *testing.T) {
	const exclude = ".git/info/exclude"
	home := t.TempDir()
	global, config, configured := filepath.Join(home, "git", "ignore"), filepath.Join(home, "git", "config"), filepath.Join(home, "git", "mine")
	for _, test := range []struct {
		name          string
		before, after map[string]string // files to write; a rule file is replaced whole
		want          []string
	}{
		{"exclude file", nil, map[string]string{exclude: "helper.txt\n", "helper.txt": ""}, []string{"helper.txt"}},
		{"global ignore file", nil, map[string]string{global: "helper.txt\n", "helper.txt": ""}, []string{"helper.txt"}},
		{"configured global ignore file", map[string]string{config: "[core]\n\texcludesFile = " + filepath.ToSlash(configured) + "\n", configured: "*.log\n"},
			map[string]string{configured: "*.log\nhelper.txt\n", "a.log": "", "helper.txt": ""}, []string{"helper.txt"}},
		{"directory with tracked files", nil,
			map[string]string{exclude: "/pkg/\n", "pkg/helper.txt": "", "pkg/build/out": ""}, []string{"pkg/helper.txt"}},
		{"old rule with a committed exception", map[string]string{exclude: "keep/\n"},
			map[string]string{exclude: "keep/\nhelper.txt\n", "keep/helper.txt": ""}, []string{"keep/helper.txt"}},
		{"old rules and a new one", map[string]string{exclude: "*.log\n", global: ".idea/\n"},
			map[string]string{exclude: "*.log\r\nhelper.txt\r\n", "a.log": "", ".idea/x": "", "helper.txt": ""}, []string{"helper.txt"}},
		{"old rule without its exception", map[string]string{exclude: "*.txt\n!helper.txt\n"},
			map[string]string{exclude: "*.txt\n", "helper.txt": "", "scratch.txt": ""}, []string{"helper.txt"}},
		{".gitignore that hides itself", nil,
			map[string]string{"pkg/.gitignore": ".gitignore\nhelper.txt\n", "pkg/helper.txt": ""}, []string{"pkg/.gitignore", "pkg/helper.txt"}},
		{".gitignore that hides itself below a new rule", nil,
			map[string]string{exclude: "/pkg/\n", "pkg/.gitignore": "*\n", "pkg/helper.txt": ""}, []string{"pkg/.gitignore"}},
		{"changed .gitignore that hides itself and an old file", map[string]string{"pkg/.gitignore": ".gitignore\n*.env\n", "pkg/local.env": ""},
			map[string]string{"pkg/.gitignore": ".gitignore\n*.env\nhelper.txt\n", "pkg/helper.txt": ""}, []string{"pkg/helper.txt"}},

		{"committed rule", nil, map[string]string{"build/out": "", "pkg/build/out": ""}, nil},
		{"committed global ignore file", map[string]string{config: "[core]\n\texcludesFile = pkg/tracked.txt\n"},
			map[string]string{"pkg/tracked.txt": "a.tmp\n", "a.tmp": ""}, nil},
		{"new rule that repeats an old or a committed one", map[string]string{exclude: "*.log\n"},
			map[string]string{global: "*.log\nbuild/\n", "a.log": "", "build/out": ""}, nil},
		{"old .gitignore that hides itself", map[string]string{"pkg/.gitignore": "*\n"},
			map[string]string{"pkg/new.txt": "", "pkg/sub/.gitignore": "*.x\n"}, nil},
		{"directory of a tool", nil, map[string]string{".cache/.gitignore": "*\n", ".cache/v/x": "", "pkg/.venv/.gitignore": "*\n", "pkg/.venv/lib": ""}, nil},
		{"new rule without a file", nil, map[string]string{exclude: "helper.txt\n"}, nil},
		{"verification artifacts", nil, map[string]string{exclude: "planning/\n", "planning/artifacts/verify/x": "", "planning/artifacts.txt": ""}, []string{"planning/artifacts.txt"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("GIT_CONFIG_GLOBAL", config)
			t.Setenv("XDG_CONFIG_HOME", home)
			if err := os.RemoveAll(filepath.Dir(global)); err != nil {
				t.Fatal(err)
			}
			// The exclude file of a linked worktree is that of its repository.
			repo, root := realGitRepo(t), filepath.Join(t.TempDir(), "linked")
			runGit(t, repo, "worktree", "add", root)
			write := func(files map[string]string) {
				t.Helper()
				for name, data := range files {
					switch {
					case name == exclude:
						name = filepath.Join(repo, name)
					case !filepath.IsAbs(name):
						name = filepath.Join(root, name)
					}
					writeFile(t, name, data)
				}
			}
			write(map[string]string{".gitignore": "build/\n!keep/\n", "pkg/tracked.txt": "", "pkg/sub/tracked.txt": ""})
			runGit(t, root, "add", ".")
			runGit(t, root, "commit", "-m", "files")
			write(test.before)
			before, err := loopIgnoredFiles(root)
			if err != nil {
				t.Fatal(err)
			}
			write(test.after)
			runGit(t, root, "commit", "--all", "--allow-empty", "-m", "child")
			if status := gitOutput(t, root, "status", "--porcelain", "--untracked-files=all"); status != "" {
				t.Fatalf("Git itself shows %q", status)
			}
			got, err := newlyHiddenFiles(root, "planning/artifacts", before)
			if err != nil || !slices.Equal(got, test.want) {
				t.Fatalf("hidden files %q, %v; want %q", got, err, test.want)
			}
		})
	}
}
