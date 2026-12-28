//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tessariq/taskrail/internal/taskrail"
)

// T-572: the refusal must come before the implicit bootstrap, which writes to the
// source, and before a dry run reports a plan. Only the version is old here: with a
// real old Git, a parallel loop can fail as late as after its tasks have run.
func TestLoopRefusesAnOldGitBeforeAnyWork(t *testing.T) {
	clearLoopExecutionEnvironment(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	old := t.TempDir()
	script := "#!/bin/sh\ncase \" $* \" in *' version '*) echo 'git version 2.14.6'; exit ;; esac\nexec '" + git + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(old, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", old+string(os.PathListSeparator)+os.Getenv("PATH"))
	parallel := []string{"--parallel", "2", "--max-iterations", "2", "--check", git}

	for name, mode := range map[string][]string{"parallel": parallel, "sequential with a check": {"--check", git}} {
		t.Run(name, func(t *testing.T) {
			repo, started := setupUninitializedGitRepo(t), filepath.Join(t.TempDir(), "started")
			assertLoopResultRefusal(t, repo, t.TempDir(), taskrail.MachineCodeUnsupported, slices.Concat(mode, []string{"--", "touch", started})...)
			assertNoLocalBootstrap(t, repo)
			if _, err := os.Stat(started); !os.IsNotExist(err) {
				t.Errorf("refused loop started a child: %v", err)
			}
		})
	}
	t.Run("dry run", func(t *testing.T) {
		setupLoopDryRunRepo(t)
		stdout, _, err := runRootSplit(t, slices.Concat([]string{"loop", "--dry-run", "--json"}, parallel)...)
		if err == nil {
			t.Fatalf("dry run accepted Git 2.14.6: %s", stdout)
		}
		failure := decodeMachineError(t, stdout)
		if failure.Code != taskrail.MachineCodeUnsupported || !strings.Contains(failure.Message, "2.14.6") || !strings.Contains(failure.Message, "2.29") {
			t.Errorf("want unsupported with the found and the needed version, got %+v", failure)
		}
		if stdout, _, err := runRootSplit(t, "loop", "--dry-run", "--parallel", "2"); err != nil {
			t.Errorf("effective width of one needs no newer Git: %v (%s)", err, stdout)
		}
	})
}
