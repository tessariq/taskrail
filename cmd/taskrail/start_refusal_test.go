package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/tessariq/taskrail/internal/durabletx"
	"github.com/tessariq/taskrail/internal/taskrail"
)

// startRefusal is one refusal that a command returns before its own work.
type startRefusal struct {
	name  string
	cause error
	// onlyStart limits it to the commands that start a local plan implicitly.
	onlyStart bool
}

// observeStartRefusals produces the refusals with the code that every command runs, so
// that a changed code reaches the check below. It has one cause for each code they return
// today, so a new code, or a changed one of another cause, needs a new entry.
func observeStartRefusals(t *testing.T) []startRefusal {
	t.Helper()
	const marker = ".taskrail/config.yml"
	const layout2 = "layout_version: 2\nspecs_dir: specs\nplanning_dir: planning\nstorage_mode: committed\nimplementation_review_max_rounds: 1\n"
	write := func(root, name, content string) {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFileCLI(t, path, content)
	}
	var refusals []startRefusal
	add := func(name, want string, cause error, onlyStart bool) {
		if cause == nil || taskrail.MachineFailureFor(cause).Code != want {
			t.Fatalf("%s = %v, want %s", name, cause, want)
		}
		refusals = append(refusals, startRefusal{name, cause, onlyStart})
	}

	_, err := taskrail.NewService(t.TempDir())
	add("no repository", taskrail.MachineCodeNotInitialized, err, false)

	for _, state := range []struct {
		name, want string
		files      map[string]string
		onlyStart  bool
	}{
		{"mixed state", taskrail.MachineCodeRepositoryInvalid, map[string]string{marker: layout2, ".taskrail/local/planning/x": ""}, false},
		{"newer layout", taskrail.MachineCodeIncompatibleLayout, map[string]string{marker: "layout_version: 99\n"}, false},
		{"fenced marker", taskrail.MachineCodeMigrationInProgress, map[string]string{
			marker: layout2 + "migration_fence:\n  from_layout_version: 1\n  transaction_id: " + fencedTxID + "\n"}, false},
		{"pending recovery", taskrail.MachineCodeRecoveryPending, map[string]string{".git/taskrail/transactions/x": ""}, false},
		{"own specs", taskrail.MachineCodePathBlocked, map[string]string{"specs/api.md": ""}, true},
		{"held lock", taskrail.MachineCodeLockHeld, map[string]string{".git/taskrail/mutation.lock": "unreadable"}, true},
		{"marker not ignored", taskrail.MachineCodeValidationFailed, map[string]string{".gitignore": "!" + marker + "\n",
			".git/info/exclude": "# taskrail local planning begin\n" + marker + "\n.taskrail/local/\n# taskrail local planning end\n"}, true},
	} {
		root := setupUninitializedGitRepo(t)
		for name, content := range state.files {
			write(root, name, content)
		}
		svc, cause := taskrail.NewService(root)
		if cause == nil && state.onlyStart {
			_, cause = svc.BootstrapLocalIfUninitialized()
		}
		add(state.name, state.want, cause, state.onlyStart)
	}

	// The repository changes after this start found no marker.
	for _, change := range []struct {
		name, want string
		apply      func(root string)
	}{
		{"parallel start", taskrail.MachineCodeDestinationExists, func(root string) { write(root, marker, layout2) }},
		{"Git directory gone", taskrail.MachineCodeUnsupported, func(root string) {
			if err := os.RemoveAll(filepath.Join(root, ".git")); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		root := setupUninitializedGitRepo(t)
		svc, err := taskrail.NewService(root)
		if err != nil {
			t.Fatal(err)
		}
		change.apply(root)
		_, err = svc.Init(taskrail.InitInput{Local: true})
		add(change.name, change.want, err, true)
	}

	// These need an edit by another process in the middle of the transaction.
	for _, kind := range []durabletx.Kind{durabletx.KindConflict, durabletx.KindRollbackFailed} {
		code, _ := (&durabletx.Error{Kind: kind}).MachineCode()
		add("transaction "+code, code, taskrail.WithMachineErrorCode(code, errors.New(code)), true)
	}
	return refusals
}

// A refusal outside the contract of its command left stdout empty (T-545). The commands
// come from the CLI itself, so a new one is checked without a row here.
func TestEveryCommandPublishesStartRefusals(t *testing.T) {
	refusals := observeStartRefusals(t)
	checked := 0
	for _, constructed := range constructedCommands(newRootCmd(nil), "") {
		cmd := constructed.cmd
		if cmd.Flags().Lookup("json") == nil {
			continue
		}
		if apply := cmd.Flags().Lookup("apply"); apply != nil {
			if err := apply.Value.Set("true"); err != nil {
				t.Fatal(err)
			}
		}
		starts := implicitLocalBootstrapCommand(cmd)
		for _, refusal := range refusals {
			if refusal.onlyStart && !starts {
				continue
			}
			checked++
			document, err := publishedRefusal(t, cmd, refusal)
			if document == "" {
				t.Errorf("%s, %s: no document: %v", constructed.path, refusal.name, err)
				continue
			}
			failure := decodeMachineError(t, document)
			if want := taskrail.MachineFailureFor(refusal.cause).Code; failure.Code != want || failure.Message != refusal.cause.Error() {
				t.Errorf("%s, %s: published %s %q, want %s %q", constructed.path, refusal.name, failure.Code, failure.Message, want, refusal.cause)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no command was checked")
	}
}

// The check above encodes the document of the loop itself, so this one runs the loop.
func TestLoopWritesARefusedStartToItsResultFile(t *testing.T) {
	repo := setupUninitializedGitRepo(t)
	if err := os.Mkdir(filepath.Join(repo, "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFileCLI(t, filepath.Join(repo, "specs", "api.md"), "")
	result := filepath.Join(t.TempDir(), "result.json")
	_, _, err := runRootSplit(t, "loop", "--result-file", result, "--", "not-run")
	if err == nil {
		t.Fatal("the loop started a plan beside the files of the project")
	}
	failure := decodeMachineError(t, readFileCLI(t, result))
	if failure.Code != taskrail.MachineCodePathBlocked || failure.Message != err.Error() {
		t.Fatalf("result file has %s %q, want the refusal %q", failure.Code, failure.Message, err)
	}
}

// publishedRefusal returns the document a command publishes. An executing loop has only
// its result file; its stdout belongs to the dry run, which never starts a plan.
func publishedRefusal(t *testing.T, cmd *cobra.Command, refusal startRefusal) (string, error) {
	t.Helper()
	if machineCommandPath(cmd) == "loop" {
		document, err := taskrail.EncodeLoopResultFileDocument(nil, refusal.cause, nil)
		if err != nil || refusal.onlyStart {
			return string(document), err
		}
	}
	var stdout bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetContext(context.Background())
	rememberAmbientWarnings(cmd, nil)
	if err := cmd.Flags().Set("json", "true"); err != nil {
		t.Fatal(err)
	}
	err := publishMachineError(cmd, refusal.cause, nil)
	return stdout.String(), err
}

// The contract refuses the document, but the user still has to learn what happened.
func TestUnpublishableErrorKeepsItsCause(t *testing.T) {
	cause := errors.New("the original refusal")
	refusal := startRefusal{cause: taskrail.WithMachineErrorCode(taskrail.MachineCodeTaskNotFound, cause)}
	for command, code := range map[string]string{"status": taskrail.MachineCodeTaskNotFound, "loop": "result_file_publish_failed"} {
		cmd, _, err := newRootCmd(nil).Find([]string{command})
		if err != nil {
			t.Fatal(err)
		}
		document := ""
		if command == "loop" {
			cmd.SetContext(context.Background())
			rememberAmbientWarnings(cmd, nil)
			err = publishLoopResultFile(cmd, nil, nil, refusal.cause, nil)
		} else {
			document, err = publishedRefusal(t, cmd, refusal)
		}
		if document != "" || err == nil || taskrail.MachineFailureFor(err).Code != code || !strings.Contains(err.Error(), cause.Error()) || !strings.Contains(err.Error(), "contract does not allow") {
			t.Errorf("%s published %q, error %v", command, document, err)
		}
	}
}
