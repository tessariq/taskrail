package taskrail

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Each case replays one commit and stages what a conflict child left (T-592).
func TestParallelReplayMarkersMustBeGone(t *testing.T) {
	// A merge driver may write markers without a label.
	if got := strings.Join(conflictMarkerLines([]byte("<<<<<<<\n>>>>>>>\r\n>x\n==x\n")), ","); got != "<<<<<<<,>>>>>>>" {
		t.Errorf("marker lines = %q", got)
	}
	const text = "1\n2\n3\n4\n5\n6\n7\n8\n9\n"
	// The marker lines of a tutorial, which a resolution may keep or combine.
	const tutorial = "<<<<<<< HEAD\nyours\n=======\ntheirs\n>>>>>>> topic\n"
	edit := func(pairs ...string) string { return strings.NewReplacer(pairs...).Replace(text) }
	crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	ours, theirs := edit("2", "ours"), edit("2", "theirs")
	type files map[string]string // an empty text deletes the file
	leaveAsReplayed := func(string) files { return nil }
	for name, tc := range map[string]struct {
		base, ours, theirs files
		style              string
		resolve            func(replayed string) files
		want               string // the files that the rejection names
	}{
		"one of two hunks left": {
			base:   files{"a.txt": text},
			ours:   files{"a.txt": edit("2", "ours", "8", "ours")},
			theirs: files{"a.txt": edit("2", "theirs", "8", "theirs")},
			resolve: func(replayed string) files {
				return files{"a.txt": "1\nboth\n" + replayed[strings.Index(replayed, "3\n"):]}
			},
			want: "a.txt",
		},
		"only a separator left, converted line endings": {
			base:    files{"a.txt": crlf(text)},
			ours:    files{"a.txt": crlf(ours)},
			theirs:  files{"a.txt": crlf(theirs)},
			resolve: func(string) files { return files{"a.txt": edit("2", "ours\n=======\ntheirs")} },
			want:    "a.txt",
		},
		"only the base marker left, custom size": {
			base:   files{"a.txt": text, ".gitattributes": "* -text conflict-marker-size=3\n"},
			ours:   files{"a.txt": ours},
			theirs: files{"a.txt": theirs},
			style:  "diff3",
			resolve: func(replayed string) files {
				marker := replayed[strings.Index(replayed, "||| "):]
				return files{"a.txt": edit("2", "both\n"+marker[:strings.Index(marker, "\n")])}
			},
			want: "a.txt",
		},
		"moved to another file": {
			base:    files{"a.txt": text},
			ours:    files{"a.txt": ours},
			theirs:  files{"a.txt": theirs},
			resolve: func(replayed string) files { return files{"a.txt": "", "grün b.txt": replayed} },
			want:    "grün b.txt",
		},
		"both sides rename, so the index has markers": {
			base:    files{"a.txt": text},
			ours:    files{"a.txt": "", "b.txt": ours},
			theirs:  files{"a.txt": "", "c.txt": theirs},
			resolve: leaveAsReplayed,
			want:    "b.txt, c.txt",
		},
		"renamed to the name of a new directory": {
			base:    files{"a.txt": text},
			ours:    files{"a.txt": "", "b": ours},
			theirs:  files{"a.txt": theirs, "b/c.txt": "new\n"},
			resolve: leaveAsReplayed,
			want:    "b~HEAD",
		},
		"tutorial left unresolved": {
			base:    files{"a.txt": tutorial + text},
			ours:    files{"a.txt": tutorial + ours},
			theirs:  files{"a.txt": tutorial + theirs},
			resolve: leaveAsReplayed,
			want:    "a.txt",
		},
		"tutorials of every version kept, in a directory": {
			base:    files{"docs/a.txt": edit("2", "||||||| old")},
			ours:    files{"docs/a.txt": edit("2", tutorial)},
			theirs:  files{"docs/a.txt": edit("2", "<<<<<<< mine")},
			style:   "diff3",
			resolve: func(string) files { return files{"docs/a.txt": edit("2", tutorial+"||||||| old\n<<<<<<< mine")} },
		},
		"both sides rename without markers, HEAD adds a heading": {
			base:    files{"a.txt": text},
			ours:    files{"a.txt": "", "b.txt": text + "Install\n=======\n"},
			theirs:  files{"a.txt": "", "c.txt": text},
			resolve: leaveAsReplayed,
		},
		"heading in a file that only the child edits": {
			base:   files{"a.txt": text, "guide.rst": "Install\n=======\n"},
			ours:   files{"a.txt": ours},
			theirs: files{"a.txt": theirs},
			resolve: func(string) files {
				return files{"a.txt": edit("2", "both"), "guide.rst": "Install\n=======\nboth\n"}
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			repo := realGitRepo(t)
			write := func(changes files) {
				t.Helper()
				for file, content := range changes {
					path := filepath.Join(repo, file)
					if content != "" {
						writeFile(t, path, content)
					} else if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				}
				runGit(t, repo, "add", "--all")
			}
			commit := func(changes files) string {
				t.Helper()
				write(changes)
				runGit(t, repo, "commit", "--quiet", "-m", "change")
				return gitOutput(t, repo, "rev-parse", "HEAD")
			}
			// The host must not convert the exact bytes.
			writeFile(t, filepath.Join(repo, ".gitattributes"), "* -text\n")
			base := commit(tc.base)
			// The commit of a submodule is not in this repository.
			if err := os.Mkdir(filepath.Join(repo, "module"), 0o755); err != nil {
				t.Fatal(err)
			}
			runGit(t, repo, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",module")
			candidate := commit(tc.theirs)
			runGit(t, repo, "reset", "--quiet", "--hard", base)
			commit(tc.ours)
			if tc.style != "" {
				runGit(t, repo, "config", "merge.conflictStyle", tc.style)
			}
			if err := exec.Command("git", "-C", repo, "cherry-pick", "--no-commit", candidate).Run(); err == nil {
				t.Fatal("the replay did not conflict")
			}
			conflicts, err := parallelConflictedFiles(repo)
			if err != nil {
				t.Fatal(err)
			}
			markers, err := readParallelReplayMarkers(repo, candidate, conflicts)
			if err != nil {
				t.Fatal(err)
			}
			replayed, _ := os.ReadFile(filepath.Join(repo, "a.txt"))
			write(tc.resolve(string(replayed)))

			err = markers.requireGone()

			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.HasSuffix(err.Error(), "replay: "+tc.want)) {
				t.Errorf("verdict = %v, want a rejection of %q", err, tc.want)
			}
		})
	}
}
