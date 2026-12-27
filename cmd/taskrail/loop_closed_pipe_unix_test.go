//go:build unix

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// T-554: only a process of its own shows that SIGPIPE does not end the loop. A
// child must still get the default action, which ends the inner shell with 141.
func TestLoopOutlivesItsClosedOutputPipe(t *testing.T) {
	helper, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	const talk = `echo run >>"$LOOP_TEST_STARTS"; sh -c 'kill -PIPE $$'; echo $? >>"$LOOP_TEST_STARTS"; echo noise; echo noise >&2; exec sleep 60`
	for _, test := range []struct {
		name         string
		closedStderr bool // instead of stdout, and without a result file
		child        []string
		starts       string
		exit         int
		want         []string // in the result file or on the open stream
	}{
		{"stdout while a child writes", false, []string{"sh", "-c", talk}, "run 141", 1, []string{`"code": "child_failed"`, `"code": "child_stream_failed"`}},
		// The loop also warns about the stale skill before it starts.
		{"stderr from the start", true, []string{"sh", "-c", talk}, "run 141", 1, []string{"outcome:child_failed", "child_stream_failed: "}},
		{"stdout until the final report", false, []string{helper, "loop-child"}, "T-001-ready T-002-ready", 0, []string{`"result": {`, `"outcome": "no_work"`}},
	} {
		t.Run(test.name, func(t *testing.T) {
			setupLoopRun(t, "T-001-ready", "T-002-ready")
			stageSkillSkew(t, ".")
			runLoopGit(t, ".", "add", ".")
			runLoopGit(t, ".", "commit", "-m", "stale skill")
			starts, resultFile := filepath.Join(t.TempDir(), "starts"), filepath.Join(t.TempDir(), "result.json")
			t.Setenv("LOOP_TEST_REJECT", "none")
			t.Setenv("LOOP_TEST_STARTS", starts)
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer writer.Close()
			if err := reader.Close(); err != nil {
				t.Fatal(err)
			}
			var open bytes.Buffer
			args := []string{"loop", "--max-iterations", "2"}
			if !test.closedStderr {
				args = append(args, "--result-file", resultFile)
			}
			loop := exec.Command(helper, append(append(args, "--"), test.child...)...)
			loop.Stdout, loop.Stderr = writer, &open
			if test.closedStderr {
				loop.Stdout, loop.Stderr = &open, writer
			}

			err = loop.Run()

			if loop.ProcessState.ExitCode() != test.exit {
				t.Errorf("loop ended with %v, want exit %d", err, test.exit)
			}
			if record, _ := os.ReadFile(starts); strings.Join(strings.Fields(string(record)), " ") != test.starts {
				t.Errorf("children recorded %q, want %q", record, test.starts)
			}
			if output, err := runRoot(t, "lock", "status", "--json"); err != nil || !strings.Contains(output, `"held": false`) {
				t.Errorf("lock status = %s (%v), want it released", output, err)
			}
			if !test.closedStderr && !strings.Contains(open.String(), "installed skills were written by") {
				t.Error("stderr lacks the warning about the stale skill")
			}
			document, _ := os.ReadFile(resultFile)
			for _, want := range test.want {
				if !strings.Contains(string(document)+open.String(), want) {
					t.Errorf("neither result file nor open stream has %q", want)
				}
			}
			if t.Failed() {
				t.Logf("open stream:\n%s\nresult:\n%s", &open, document)
			}
		})
	}
}
