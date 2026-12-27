//go:build unix

package main

import (
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// T-570: a closed terminal sends SIGHUP and takes no more output. That ends a loop
// like Ctrl-C, unless nohup made it ignore the signal. A child always gets the
// signal's action from the environment of the loop, not from the loop.
func TestLoopEndsWhenItsTerminalCloses(t *testing.T) {
	helper, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// The outer shell would report the end of the inner one to the closed stderr.
	const inherited = `exec 2>/dev/null; sh -c 'kill -HUP $$'; echo $? >>"$LOOP_TEST_STARTS"; `
	for _, test := range []struct {
		name     string
		ignored  bool
		parallel bool
		child    string
		starts   string
		exit     int
		want     string
	}{
		{name: "while a child runs, and again during cleanup", child: inherited + `trap 'kill -HUP $PPID; exit' TERM; kill -HUP $PPID; for i in $(seq 500); do sleep 0.01; done`, starts: "129", exit: 1,
			want: "the loop was interrupted while the child for T-001-ready ran: hangup signal received"},
		{name: "while workers run", parallel: true, child: `kill -HUP $PPID; exec sleep 60`, exit: 1,
			want: "the loop was interrupted before its workers finished: hangup signal received"},
		{name: "under nohup", ignored: true, child: inherited + `kill -HUP $PPID; exec "$0" loop-child`, starts: "0 T-001-ready 0 T-002-ready",
			want: `"outcome": "no_work"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			setupLoopRun(t, "T-001-ready", "T-002-ready")
			starts, resultFile := filepath.Join(t.TempDir(), "starts"), filepath.Join(t.TempDir(), "result.json")
			t.Setenv("LOOP_TEST_REJECT", "none")
			t.Setenv("LOOP_TEST_STARTS", starts)
			// The loop then gets the default action, even if the test runs under nohup.
			signals := make(chan os.Signal, 1)
			signal.Notify(signals, syscall.SIGHUP)
			defer signal.Stop(signals)
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer writer.Close()
			if err := reader.Close(); err != nil {
				t.Fatal(err)
			}
			args := []string{"loop", "--max-iterations", "2", "--result-file", resultFile}
			if test.parallel {
				useLoopWorkspaces(t)
				args = append(args, "--parallel", "2", "--check", helper)
			}
			start := `exec "$0" "$@"`
			if test.ignored {
				start = `trap '' HUP; ` + start
			}
			args = append(args, "--", "sh", "-c", test.child, helper)
			loop := exec.Command("sh", append([]string{"-c", start, helper}, args...)...)
			loop.Stdout, loop.Stderr = writer, writer

			err = loop.Run()

			if loop.ProcessState.ExitCode() != test.exit {
				t.Errorf("loop ended with %v, want exit %d", err, test.exit)
			}
			if document, _ := os.ReadFile(resultFile); !strings.Contains(string(document), test.want) {
				t.Errorf("result file lacks %q:\n%s", test.want, document)
			}
			if record, _ := os.ReadFile(starts); strings.Join(strings.Fields(string(record)), " ") != test.starts {
				t.Errorf("children recorded %q, want %q", record, test.starts)
			}
			if output, err := runRoot(t, "lock", "status", "--json"); err != nil || !strings.Contains(output, `"held": false`) {
				t.Errorf("lock status = %s (%v), want it released", output, err)
			}
		})
	}
}
