package main

import (
	"cmp"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tessariq/taskrail/internal/repolock"
)

// The step that `lock status` prints has to be the one that works (T-506). A
// lock names a transaction ID whether or not that transaction was ever retained,
// and `lock clear` refuses while anything is, so each case below is a state in
// which the ID alone gives the wrong advice.

const (
	stagedFileName = ".taskrail-durable-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	// ownStagedFileName is a name that transaction fencedTxID gives a file.
	ownStagedFileName = ".taskrail-durable-27dd3be5b243e796e4bf206dc4f5a43f"
)

var printedLockCommand = regexp.MustCompile(`taskrail (?:lock clear|recover) [0-9a-f]{32}[^\n]*`)

func TestLockStatusPrintsOnlyCommandsThatWork(t *testing.T) {
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	const (
		otherHost = "a-host-that-is-not-this-one"
		otherTx   = "fedcba9876543210fedcba9876543210"
		// No system assigns this pid, so it cannot be reused while a case runs.
		deadPID        = 1 << 30
		clearCommand   = "taskrail lock clear " + fencedLockID
		recoverCommand = "taskrail recover " + fencedTxID
	)
	now := time.Now().UTC().Format(time.RFC3339)
	otherWorktree, unrelated := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(unrelated, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	preparing := map[string]string{fencedTxID + ".preparing.json": preparingMarker()}
	damaged := map[string]string{fencedTxID + "/journal.json": "{"}
	for name, test := range map[string]struct {
		owner    repolock.Owner
		retained map[string]string
		command  string
		refused  bool
		want     []string
	}{
		"killed loop": {owner: repolock.Owner{Command: "loop"}, command: clearCommand,
			want: []string{"can outlive it", "clear (only when the owner is gone): " + clearCommand}},
		"owner elsewhere": {owner: repolock.Owner{Host: otherHost}, command: clearCommand,
			want: []string{"cannot check", otherHost, "only when the owner is gone"}},
		"live owner":                    {owner: repolock.Owner{PID: os.Getpid(), StartedAt: now}, want: []string{"is in use on this host", "Wait", "Move only the lock file"}},
		"reused pid":                    {owner: repolock.Owner{PID: os.Getpid()}, command: clearCommand},
		"reused pid with a transaction": {owner: repolock.Owner{PID: os.Getpid()}, retained: preparing, command: recoverCommand},
		"live owner with a transaction": {owner: repolock.Owner{PID: os.Getpid(), StartedAt: now}, retained: preparing,
			want: []string{"is in use on this host"}},
		"another transaction": {retained: map[string]string{otherTx + "/journal.json": "{"},
			want: []string{"unknown:", otherTx, "Keep ", "mutation.lock"}},
		"an unknown file": {retained: map[string]string{"notes.txt": ""},
			want: []string{"unknown:", "notes.txt", "Keep ", "mutation.lock"}},
		"only a staged file": {retained: map[string]string{stagedFileName: ""}, command: clearCommand,
			want: []string{"unknown:", stagedFileName, "Move "}},
		"only a staged file of its transaction": {retained: map[string]string{ownStagedFileName: ""}, command: recoverCommand},
		"another worktree has to recover": {owner: repolock.Owner{RepositoryRoot: otherWorktree}, retained: damaged,
			want: []string{"`taskrail lock status` in " + otherWorktree}},
		"another worktree is gone": {owner: repolock.Owner{RepositoryRoot: unrelated}, retained: damaged,
			command: recoverCommand, refused: true,
			want: []string{"unknown:", "Keep ", "worktree in a new place, fix what the message names, then recover", "in another place", "was removed"}},
		"moved repository": {owner: repolock.Owner{RepositoryRoot: filepath.Join(unrelated, "gone")}, retained: preparing,
			command: recoverCommand},
	} {
		t.Run(name, func(t *testing.T) {
			root := setupRepo(t)
			owner := fencedOwner(root, cmp.Or(test.owner.PID, deadPID), cmp.Or(test.owner.Host, host))
			owner.StartedAt = cmp.Or(test.owner.StartedAt, owner.StartedAt)
			owner.Command = cmp.Or(test.owner.Command, owner.Command)
			owner.RepositoryRoot = cmp.Or(test.owner.RepositoryRoot, owner.RepositoryRoot)
			writeFencedLock(t, root, owner)
			if owner.RepositoryRoot == otherWorktree {
				linked := filepath.Join(root, ".git", "worktrees", "other")
				if err := os.MkdirAll(linked, 0o755); err != nil {
					t.Fatal(err)
				}
				writeFileCLI(t, filepath.Join(linked, "commondir"), "../..\n")
				writeFileCLI(t, filepath.Join(otherWorktree, ".git"), "gitdir: "+linked+"\n")
			}
			for relative, body := range test.retained {
				writeRetained(t, root, relative, body)
			}
			before := treeDigests(t, root)

			text, err := runRoot(t, "lock", "status")
			if err != nil {
				t.Fatalf("lock status: %v (%s)", err, text)
			}
			assertSameTree(t, before, treeDigests(t, root))
			for _, want := range test.want {
				if !strings.Contains(text, want) {
					t.Errorf("lock status misses %q: %s", want, text)
				}
			}
			printed := printedLockCommand.FindAllString(text, -1)
			if test.command == "" {
				if len(printed) != 0 {
					t.Fatalf("lock status printed %q, want no command", printed)
				}
				return
			}
			if len(printed) != 1 || !strings.HasPrefix(printed[0], test.command) {
				t.Fatalf("lock status printed %q, want one %q command", printed, test.command)
			}
			if test.refused {
				return
			}
			if _, staged := test.retained[stagedFileName]; staged {
				if err := os.Rename(filepath.Join(root, ".git", "taskrail", "transactions", stagedFileName), filepath.Join(root, stagedFileName)); err != nil {
					t.Fatal(err)
				}
			}
			if out, err := runRoot(t, strings.Fields(printed[0])[1:]...); err != nil {
				t.Fatalf("printed command %q: %v (%s)", printed[0], err, out)
			}
		})
	}
}

// lock status admits a repository that lock clear refuses.
func TestLockStatusDoesNotPrintARefusedClearAsTheStep(t *testing.T) {
	root := setupRepo(t)
	seedFencedLock(t, root, deadCLIPID(t), "a-host-that-is-not-this-one")
	writeFileCLI(t, filepath.Join(root, ".taskrail", "config.yml"), "layout_version: 2\nspecs_dir: specs\nplanning_dir: planning\nstorage_mode: committed\n"+
		"implementation_review_max_rounds: 1\nmigration_fence:\n  from_layout_version: 1\n  transaction_id: "+fencedTxID+"\n")

	text, err := runRoot(t, "lock", "status")
	if err != nil || !strings.Contains(text, "unknown: `lock clear` refuses") || !strings.Contains(text, "layout migration is in progress") {
		t.Fatalf("lock status = %v: %s", err, text)
	}
}

func TestLockStatusChecksWhatIsRetainedWithoutALock(t *testing.T) {
	recoverStep := "recover: taskrail recover " + fencedTxID
	for name, test := range map[string]struct {
		file, body string
		want       []string
		recovers   bool
	}{
		"accepted":     {fencedTxID + ".preparing.json", preparingMarker(), []string{recoverStep}, true},
		"refused":      {fencedTxID + "/journal.json", "{", []string{"unknown:", "Keep ", "worktree where the command was interrupted", recoverStep}, false},
		"staged file":  {stagedFileName, "", []string{"unknown:", "Move these files"}, false},
		"unknown file": {"notes.txt", "", []string{"unknown:", "Keep "}, false},
	} {
		t.Run(name, func(t *testing.T) {
			root := setupRepo(t)
			writeRetained(t, root, test.file, test.body)

			if out, err := runRoot(t, "validate"); err == nil || !strings.Contains(err.Error(), "taskrail lock status") {
				t.Fatalf("pending recovery does not name lock status: %v (%s)", err, out)
			}
			text, err := runRoot(t, "lock", "status")
			if err != nil {
				t.Fatalf("lock status: %v (%s)", err, text)
			}
			for _, want := range test.want {
				if !strings.Contains(text, want) {
					t.Errorf("lock status misses %q: %s", want, text)
				}
			}
			if strings.Contains(text, "unknown:") == test.recovers {
				t.Errorf("lock status = %s", text)
			}
			if test.recovers {
				if out, err := runRoot(t, "recover", fencedTxID); err != nil {
					t.Fatalf("recover: %v (%s)", err, out)
				}
			}
		})
	}
}

func TestLockRefusalsNameTheStepThatWorks(t *testing.T) {
	root := setupRepo(t)
	raw := seedFencedLock(t, root, deadCLIPID(t), "a-host-that-is-not-this-one")
	recoverArgs := []string{"recover", fencedTxID, "--take-over-lock", fencedLockID, "--expect-sha256", sha256Digest(raw)}
	writer := []string{"task", "new", "--title", "Example", "--spec-ref", "specs/v0.1.0.md#summary"}
	refuses := func(want, not string, args ...string) {
		t.Helper()
		out, err := runRoot(t, args...)
		if err == nil || !strings.Contains(err.Error(), want) || not != "" && strings.Contains(err.Error(), not) {
			t.Errorf("%v = %v (%s), want %q", args, err, out, want)
		}
	}
	refuses("taskrail lock clear "+fencedLockID+" --expect-sha256 "+sha256Digest(raw), "", recoverArgs...)
	refuses("run `taskrail lock status`", "", writer...)

	// `lock clear` refuses while anything else is retained.
	writeRetained(t, root, "notes.txt", "")
	refuses("run `taskrail lock status`", "lock clear", recoverArgs...)

	// `lock status` cannot read this record, so it has to name the way out itself.
	if err := os.RemoveAll(filepath.Join(root, ".git", "taskrail", "transactions")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(repolock.LockPath(gitLockRepository(root)), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	refuses("run `taskrail lock status`", "", writer...)
	refuses("then move this file", "", "lock", "status")
}
