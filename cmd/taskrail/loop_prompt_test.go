package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tessariq/taskrail/internal/taskrail"
)

// T-471: an authorized replacement that is gone when a later child would start
// resolves to the built-in prompt, which needs no authorization. The loop must
// stop there and say why, in the result file and on the terminal.
func TestLoopStartsNoChildWithAnotherPrompt(t *testing.T) {
	const first, second = "T-001-ready", "T-002-ready"
	const template = "Implement the selected task {{TASK_ID}}.\n"
	for _, test := range []struct {
		name         string
		parallel     bool
		code, starts string
		refused      int
	}{
		{name: "sequential, deleted between two children", code: "invalid_postflight", starts: first + " check", refused: 1},
		{name: "parallel, ignored and so missing from the clones", parallel: true, code: "batch_failed", refused: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			setupLoopRun(t, first, second)
			root, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			helper, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			starts, resultFile := filepath.Join(t.TempDir(), "starts"), filepath.Join(t.TempDir(), "result.json")
			t.Setenv("LOOP_TEST_REJECT", "none")
			t.Setenv("LOOP_TEST_STARTS", starts)
			prompt := filepath.Join(root, ".taskrail", "prompts", "v1", "task-implementation.md")
			writeLoopFixture(t, filepath.Join(root, ".git", "info", "exclude"), ".taskrail/prompts/\n")
			if err := os.MkdirAll(filepath.Dir(prompt), 0o755); err != nil {
				t.Fatal(err)
			}
			writeLoopFixture(t, prompt, template)
			args := []string{"loop", "--max-iterations", "2", "--check", helper, "--result-file", resultFile,
				"--allow-prompt-override-sha256", fmt.Sprintf("%x", sha256.Sum256([]byte(template)))}
			if test.parallel {
				useLoopWorkspaces(t)
				args = append(args, "--parallel", "2")
			}
			// The loop first looks at its context again after the first check, which
			// is between the two children. It is never canceled here.
			ctx := interruptWhen{context.Background(), nil, func() bool {
				if record, _ := os.ReadFile(starts); !test.parallel && strings.Contains(string(record), "check\n") {
					if err := os.RemoveAll(prompt); err != nil {
						t.Errorf("delete prompt: %v", err)
					}
				}
				return false
			}}
			var stdout bytes.Buffer
			command := newRootCmd()
			command.SetContext(ctx)
			command.SetOut(&stdout)
			command.SetArgs(append(args, "--", helper, "loop-child"))

			err = command.Execute()

			if code := loopErrorCode(err); code != test.code {
				t.Errorf("error = %v, want %s", err, test.code)
			}
			record, _ := os.ReadFile(starts)
			if got := strings.Join(strings.Fields(string(record)), " "); got != test.starts {
				t.Errorf("started %q, want %q", got, test.starts)
			}
			document, err := os.ReadFile(resultFile)
			if err != nil {
				t.Fatal(err)
			}
			var envelope struct {
				Error struct{ Details taskrail.LoopDiagnostic }
			}
			if err := json.Unmarshal(document, &envelope); err != nil {
				t.Fatal(err)
			}
			report := envelope.Error.Details
			violations := report.MutationViolations
			if report.Parallel != nil {
				for _, worker := range report.Parallel.Workers {
					violations = append(violations, worker.Violations...)
				}
			}
			if len(violations) != test.refused || report.IterationsCompleted != 2-test.refused {
				t.Errorf("iterations = %d, violations = %+v, want %d refused children", report.IterationsCompleted, violations, test.refused)
			}
			if !test.parallel && (report.RemainingTask == nil || report.RemainingTask.TaskID != second) {
				t.Errorf("remaining task = %+v, want %s", report.RemainingTask, second)
			}
			for _, violation := range violations {
				if violation.Code != "prompt_changed" || !strings.Contains(stdout.String(), "prompt_changed: "+violation.Message+"\n") {
					t.Errorf("violation %+v is not a changed prompt that the terminal reports", violation)
				}
			}
			if t.Failed() {
				t.Logf("stdout:\n%s\nresult:\n%s", &stdout, document)
			}
		})
	}
}
