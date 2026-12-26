package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/tessariq/taskrail/internal/taskrail"
)

// driftGit runs Git in the current directory with a fixed identity.
func driftGit(t *testing.T, args ...string) string {
	t.Helper()
	output, err := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "maintenance.auto=false"}, args...)...).Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(output))
}

// headDrift runs one command and returns its drift warning, or nil. It fails when
// stderr and the envelope disagree or either channel repeats the warning.
func headDrift(t *testing.T, wantErr bool, args ...string) *taskrail.MachineWarning {
	t.Helper()
	stdout, stderr, err := runRootSplit(t, append(args, "--json")...)
	if (err != nil) != wantErr {
		t.Fatalf("%v: error = %v, want error %t (stderr %q)", args, err, wantErr, stderr)
	}
	var found *taskrail.MachineWarning
	for _, warning := range decodeEnvelope(t, stdout).Warnings {
		if warning.Code != "local_head_drift" {
			continue
		}
		if found != nil {
			t.Fatalf("%v published the drift twice", args)
		}
		found = &warning
		if strings.Count(stderr, warning.Message) != 1 {
			t.Fatalf("%v: stderr = %q, want %q once", args, stderr, warning.Message)
		}
	}
	if found == nil && strings.Contains(stderr, "local plan") {
		t.Fatalf("%v: stderr = %q, but the envelope has no drift", args, stderr)
	}
	return found
}

func setupLocalPlan(t *testing.T) string {
	t.Helper()
	repo := setupUninitializedGitRepo(t)
	requireRecoveryDirectoryDurability(t, repo)
	driftGit(t, "symbolic-ref", "HEAD", "refs/heads/main")
	return repo
}

// The warning and `local status` must describe the same two snapshots (T-507), but
// only a history without the origin commit warns (T-537).
func TestLocalHeadDriftFollowsLocalStatus(t *testing.T) {
	repo := setupLocalPlan(t)
	if out, err := runRoot(t, "init", "--local"); err != nil {
		t.Fatalf("init --local: %v (%s)", err, out)
	}
	origin := filepath.Join(repo, ".taskrail", "local", "runtime", "origin.json")
	var originCommit, originObject string
	rebind := func() {
		t.Helper()
		data, err := os.ReadFile(origin)
		if err != nil {
			t.Fatal(err)
		}
		originCommit = driftGit(t, "rev-parse", "HEAD")
		originObject = filepath.Join(repo, ".git", "objects", originCommit[:2], originCommit[2:])
		bound := strings.Replace(string(data), `"head":null`, `"head":"`+originCommit+`"`, 1)
		if err := os.WriteFile(origin, []byte(bound), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	commit := func() { driftGit(t, "commit", "--quiet", "--allow-empty", "-m", "c") }
	removeOriginCommit := func() {
		t.Helper()
		if err := os.Remove(originObject); err != nil {
			t.Fatal(err)
		}
	}

	for _, step := range []struct {
		name   string
		change func()
		class  string
		warns  bool
	}{
		{"still unborn", func() {}, "unborn", false},
		{"first two commits", func() { commit(); commit() }, "unavailable", false},
		{"no drift", rebind, "same", false},
		{"tag named like the branch", func() { driftGit(t, "tag", "main") }, "same", false},
		{"new commit", commit, "descendant", false},
		{"new branch", func() { driftGit(t, "checkout", "--quiet", "-b", "feature") }, "branch_changed", false},
		{"detached at the origin commit", func() { driftGit(t, "checkout", "--quiet", "--detach", originCommit) }, "branch_changed", false},
		{"older branch", func() { driftGit(t, "checkout", "--quiet", "-b", "older", originCommit+"~1") }, "branch_changed", true},
		{"amended origin commit", func() {
			driftGit(t, "checkout", "--quiet", "-B", "main", originCommit)
			driftGit(t, "commit", "--quiet", "--allow-empty", "--amend", "-m", "amended")
		}, "diverged", true},
		// The envelope refuses text that is not UTF-8, which would lose the document.
		{"unborn branch that is not UTF-8", func() { driftGit(t, "symbolic-ref", "HEAD", "refs/heads/caf\xe9") }, "unborn", true},
		{"unrelated history", func() {
			driftGit(t, "symbolic-ref", "HEAD", "refs/heads/other")
			driftGit(t, "commit", "--quiet", "--allow-empty", "-m", "unrelated")
			driftGit(t, "branch", "-M", "main")
		}, "diverged", true},
		{"unreadable origin commit", func() {
			removeOriginCommit()
			if err := os.WriteFile(originObject, []byte("damaged"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, "diverged", false},
		// A shallow clone and garbage collection leave the same state.
		{"missing origin commit", removeOriginCommit, "diverged", true},
	} {
		step.change()
		stdout, _, err := runRootSplit(t, "local", "status", "--json")
		if err != nil {
			t.Fatalf("%s: local status: %v", step.name, err)
		}
		var status taskrail.LocalStatusResult
		decodeMachineResult(t, stdout, &status)
		if status.Drift != step.class {
			t.Fatalf("%s: drift = %q, want %q", step.name, status.Drift, step.class)
		}
		warning := headDrift(t, false, "validate")
		if (warning != nil) != step.warns {
			t.Fatalf("%s: warning = %+v, want one: %t", step.name, warning, step.warns)
		}
		if warning == nil {
			continue
		}
		for name, pair := range map[string][2]*string{
			"origin_branch":  {warning.OriginBranch, status.Origin.Branch},
			"origin_head":    {warning.OriginHead, status.Origin.Head},
			"current_branch": {warning.CurrentBranch, status.Current.Branch},
			"current_head":   {warning.CurrentHead, status.Current.Head},
		} {
			if nullableText(pair[0]) != nullableText(pair[1]) {
				t.Errorf("%s: %s = %s, local status has %s", step.name, name, nullableText(pair[0]), nullableText(pair[1]))
			}
		}
	}

	// `validate` works when Git is missing or reads another repository, and neither
	// says anything about this HEAD.
	other := t.TempDir()
	driftGit(t, "init", "--quiet", other)
	for name, value := range map[string]string{"PATH": t.TempDir(), "GIT_DIR": filepath.Join(other, ".git")} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, value)
			if warning := headDrift(t, false, "validate"); warning != nil {
				t.Errorf("warning = %+v", warning)
			}
		})
	}

	// A record that cannot be read is for `local status` to report, and one with
	// terminal controls must not reach the terminal raw.
	data, err := os.ReadFile(origin)
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range []struct {
		content string
		warns   bool
	}{
		{strings.Replace(string(data), `"main"`, `"\u001b[2J\u202e"`, 1), true},
		{"{}", false},
	} {
		if record.content == string(data) {
			t.Fatal("the record has no branch to replace")
		}
		if err := os.WriteFile(origin, []byte(record.content), 0o600); err != nil {
			t.Fatal(err)
		}
		warning := headDrift(t, false, "validate")
		if (warning != nil) != record.warns {
			t.Fatalf("record %s: warning = %+v, want one: %t", record.content, warning, record.warns)
		}
		if warning != nil && strings.ContainsAny(warning.Message, "\x1b\u202e") {
			t.Errorf("message has raw terminal controls: %q", warning.Message)
		}
	}
}

// Which invocations warn, and that the warning gates none of them (T-507).
func TestLocalHeadDriftCommands(t *testing.T) {
	setupLocalPlan(t)
	// The JSON record cannot hold this name as Git prints it. macOS cannot hold it in
	// a file name, which the commit needs.
	branch := "x\xff\xfe"
	if runtime.GOOS == "darwin" {
		branch = "x"
	}
	driftGit(t, "symbolic-ref", "HEAD", "refs/heads/"+branch)
	driftGit(t, "commit", "--quiet", "--allow-empty", "-m", "zero")
	if warning := headDrift(t, false, "next"); warning != nil {
		t.Fatalf("warning = %+v after an implicit bootstrap", warning)
	}
	stdout, _, err := runRootSplit(t, "local", "status", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var status taskrail.LocalStatusResult
	if decodeMachineResult(t, stdout, &status); status.Drift != "same" {
		t.Fatalf("drift = %q after an implicit bootstrap at the same HEAD", status.Drift)
	}
	before, _, err := runRootSplit(t, "prompt", "show", "task-review")
	if err != nil {
		t.Fatal(err)
	}
	driftGit(t, "symbolic-ref", "HEAD", "refs/heads/main")
	driftGit(t, "commit", "--quiet", "--allow-empty", "-m", "one")

	after, stderr, err := runRootSplit(t, "prompt", "show", "task-review")
	if err != nil || after != before || strings.Count(stderr, "local plan") != 1 {
		t.Fatalf("prompt show: error = %v, stdout unchanged = %t, stderr = %q", err, after == before, stderr)
	}
	if _, stderr, err := runRootSplit(t, "version"); err != nil || stderr != "" {
		t.Fatalf("version: error = %v, stderr = %q", err, stderr)
	}
	for _, step := range []struct {
		args    []string
		wantErr bool
		warns   bool
	}{
		// Refused before the command looks for its storage.
		{[]string{"block", "T-404"}, true, false},
		{[]string{"validate", "--unknown"}, true, false},
		{[]string{"start", "T-404"}, true, true},
		{[]string{"next"}, false, true},
		{[]string{"local", "promote", "--apply"}, false, true},
		// Committed storage now, with the origin record still on disk.
		{[]string{"validate"}, false, false},
	} {
		if warning := headDrift(t, step.wantErr, step.args...); (warning != nil) != step.warns {
			t.Errorf("%v: warning = %+v, want one: %t", step.args, warning, step.warns)
		}
	}
}
