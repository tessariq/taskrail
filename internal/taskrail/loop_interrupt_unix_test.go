//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package taskrail

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// interruptWhen is a context canceled by the first look at it after reached
// becomes true. That pins an interrupt to a state of the loop, not to a time.
type interruptWhen struct {
	context.Context
	cancel  context.CancelCauseFunc
	reached func() bool
}

func (c interruptWhen) Err() error {
	if c.Context.Err() == nil && c.reached() {
		c.cancel(errors.New("test interrupt"))
	}
	return c.Context.Err()
}

// watch looks for the interrupt while the loop only waits for a running program.
func (c interruptWhen) watch() {
	for c.Err() == nil {
		time.Sleep(5 * time.Millisecond)
	}
}

func newInterruptWhen(t *testing.T, reached func() bool) interruptWhen {
	t.Helper()
	inner, cancel := context.WithCancelCause(context.Background())
	t.Cleanup(func() { cancel(nil) })
	return interruptWhen{inner, cancel, reached}
}

// T-474: an interrupt stops integration at the next step. Neither the candidate
// at hand nor the caller's check nor the aggregate child takes the blame.
func TestParallelIntegrationStopsAtInterrupt(t *testing.T) {
	const first, second = "T-001-ready", "T-002-ready"
	for _, tc := range []struct {
		name     string
		at       string // the programs started so far when the interrupt arrives
		running  bool   // the last of them runs until it is interrupted
		conflict bool
		fail     string // the program that fails by itself, named as in at
		when     string
		accepted string
		rejected bool
	}{
		{name: "before a candidate's check", at: "", when: "while " + first + " was being integrated"},
		{name: "during a candidate's check", at: "check check", running: true, when: "while " + second + " was being integrated", accepted: first},
		{name: "during a conflict child", at: "check child", running: true, conflict: true, when: "while " + second + " was being integrated", accepted: first},
		{name: "between two candidates", at: "check", when: "before " + second + " was integrated", accepted: first},
		{name: "before the aggregate child", at: "check check", when: "before the aggregate child started", accepted: first + " " + second},
		{name: "during the aggregate child", at: "check check child", running: true, when: "while the aggregate child ran", accepted: first + " " + second},
		{name: "before the final check", at: "check check child", when: "before the final check started", accepted: first + " " + second},
		{name: "during the final check", at: "check check child check", running: true, when: "while the final check ran", accepted: first + " " + second},
		{name: "after a failed check", at: "check check", fail: "check check", when: "before the aggregate child started", accepted: first, rejected: true},
		{name: "after a failed conflict child", at: "check child", conflict: true, fail: "check child", when: "before the aggregate child started", accepted: first, rejected: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			record := filepath.Join(dir, "starts")
			starts := func() string {
				data, _ := os.ReadFile(record)
				return strings.Join(strings.Fields(string(data)), " ")
			}
			reached := func() bool { return starts() == tc.at }
			if tc.at == "" {
				reached = func() bool {
					// The integration commit is the last step before the check.
					roots, _ := filepath.Glob(filepath.Join(filepath.Dir(dir), "*", "integration"))
					if len(roots) != 1 {
						return false
					}
					subject, _ := gitCommand(roots[0], "log", "-1", "--format=%s")
					return strings.TrimSpace(subject) == "candidate "+first
				}
			}
			ctx := newInterruptWhen(t, reached)
			t.Setenv("LINGER_AT", "")
			if tc.running {
				t.Setenv("LINGER_AT", tc.at)
				go ctx.watch()
			}
			t.Setenv("FAIL_AT", tc.fail)
			writeFile(t, record, "")
			t.Setenv("STARTS", record)
			script := func(name string) string {
				return writeLoopScript(t, filepath.Join(dir, name), `cat >/dev/null
at=$(tr '\n' ' ' <"$STARTS")`+name+`
[ "$at" != "$LINGER_AT" ] || [ "$at" != "check check" ] || echo half >written-by-check.txt
echo `+name+` >>"$STARTS"
[ "$at" != "$FAIL_AT" ] || exit 7
[ "$at" != "$LINGER_AT" ] || exec sleep 60`)
			}
			secondFile := "second.txt"
			if tc.conflict {
				secondFile = "first.txt"
			}

			batch, violations := integrateParallelFixtures(t, ctx, LoopInvocation{MaxIterations: 1, Check: script("check"), Child: []string{script("child")}}, []parallelFixture{
				{first, map[string]string{"first.txt": first}},
				{second, map[string]string{secondFile: second}},
			})

			if got := starts(); got != tc.at {
				t.Errorf("started %q, want %q", got, tc.at)
			}
			if want := "the loop was interrupted " + tc.when + ": test interrupt"; batch.interrupt == nil || batch.interrupt.Message != want {
				t.Errorf("interrupt = %+v, want %q", batch.interrupt, want)
			}
			if len(violations) != 0 || batch.Integration.AggregatePass || strings.Join(batch.Integration.AcceptedTasks, " ") != tc.accepted {
				t.Errorf("violations = %+v, integration = %+v, want accepted %q", violations, batch.Integration, tc.accepted)
			}
			for i, worker := range batch.Workers {
				rejected := tc.rejected && i == 1
				if rejected != (worker.Outcome == "integration_failed") || rejected != (len(worker.Violations) != 0) {
					t.Errorf("worker %s = %s %+v, want rejected %t", worker.Task.TaskID, worker.Outcome, worker.Violations, rejected)
				}
			}
			root := *batch.Integration.Workspace
			if status, err := gitCommand(root, "status", "--porcelain", "--ignored"); err != nil || status != "" {
				t.Errorf("integration clone was not rolled back: %q, %v", status, err)
			}
		})
	}
}

// T-474: an interrupt prevents a publication that has not begun. One that has is
// reported as the source shows it.
func TestParallelPublicationReportsInterrupt(t *testing.T) {
	clean := func() {
		testHookParallelPublishAfterFetch, testHookParallelPublishBeforeFastForward, testHookParallelPublishAfterFastForward = nil, nil, nil
	}
	t.Cleanup(clean)
	killed := errors.New("signal: interrupt")
	for _, tc := range []struct {
		name      string
		hook      func(t *testing.T, interrupt func(), source string)
		outcome   string
		process   string
		violation string
		published bool
		next      string
	}{
		{name: "before the fast-forward", outcome: "child_failed", process: "the loop was interrupted before publication: test interrupt", next: "published nothing",
			hook: func(t *testing.T, interrupt func(), _ string) { testHookParallelPublishAfterFetch = interrupt }},
		{name: "after the last look at the source", outcome: "child_failed", process: "the loop was interrupted before publication: test interrupt", next: "published nothing",
			hook: func(t *testing.T, interrupt func(), _ string) {
				testHookParallelPublishBeforeFastForward = func() error { interrupt(); return nil }
			}},
		{name: "fast-forward killed without effect", outcome: "child_failed", process: "the loop was interrupted during publication, which left the source unchanged: test interrupt; the step ended with: signal: interrupt", next: "published nothing",
			hook: func(t *testing.T, interrupt func(), _ string) {
				// A second Ctrl-C ends the read that finds the source unchanged.
				testHookParallelPublishBeforeFastForward = func() error {
					killGitOnce(t, "symbolic-ref")
					interrupt()
					return killed
				}
			}},
		{name: "fast-forward killed halfway", outcome: "child_failed", process: "the loop was interrupted during publication: test interrupt", violation: "publish_interrupted", next: "Do not retry",
			hook: func(t *testing.T, interrupt func(), source string) {
				testHookParallelPublishBeforeFastForward = func() error {
					interrupt()
					writeFile(t, filepath.Join(source, "candidate.txt"), "cand")
					return killed
				}
			}},
		{name: "after the fast-forward", outcome: "batch_pass", published: true, next: "published",
			hook: func(t *testing.T, interrupt func(), _ string) {
				testHookParallelPublishAfterFastForward = func() error { interrupt(); return nil }
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clean()
			svc, snapshot, batch := interruptPublication(t, LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
			ctx, cancel := context.WithCancelCause(context.Background())
			tc.hook(t, func() { cancel(errors.New("test interrupt")) }, svc.paths.WorktreeRoot)
			var report LoopDiagnostic

			svc.finishParallelDelivery(ctx, snapshot, &report, batch)
			loopParallelFinishInterrupt(ctx, &report, batch)

			var process, mutation string
			for _, violation := range report.ProcessViolations {
				process += violation.Message
			}
			for _, violation := range report.MutationViolations {
				mutation += violation.Code
			}
			head := strings.TrimSpace(gitOutput(t, svc.paths.WorktreeRoot, "rev-parse", "HEAD"))
			if report.Outcome != tc.outcome || process != tc.process || mutation != tc.violation || !strings.Contains(report.NextAction, tc.next) ||
				(len(batch.Delivery.PublishedTasks) == 1) != tc.published || (head == *batch.Integration.Head) != tc.published {
				t.Errorf("source at %s, published %v, report = %+v", head, batch.Delivery.PublishedTasks, report)
			}
		})
	}
}

// T-474: no review operation starts after an interrupt, and one that was running
// leaves publication unknown.
func TestReviewDeliveryStopsAtInterrupt(t *testing.T) {
	adapter := buildCheckedReviewAdapter(t)
	for _, tc := range []struct {
		name        string
		requests    int    // the adapter's requests so far when the interrupt arrives
		mode        string // the adapter's behavior
		when        string
		publication string
	}{
		{name: "between two operations", requests: 2, when: "before the review adapter's inspect_change", publication: "refused"},
		{name: "during the merge", requests: 5, mode: "timeout", when: "during the review adapter's merge_change", publication: "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			timeout := time.Minute
			svc, snapshot, batch := interruptPublication(t, LoopInvocation{MaxIterations: 1, Child: []string{"child"}, Check: writeLoopScript(t, filepath.Join(dir, "check"), "exit 0")})
			remote, log := filepath.Join(dir, "target.git"), filepath.Join(dir, "requests")
			runGit(t, dir, "clone", "--quiet", "--bare", svc.paths.WorktreeRoot, remote)
			t.Setenv("REVIEW_TARGET", remote)
			t.Setenv("REVIEW_LOG", log)
			t.Setenv("REVIEW_MODE", tc.mode)
			source, err := svc.loopCheckSnapshot()
			if err != nil {
				t.Fatal(err)
			}
			integration, err := NewService(*batch.Integration.Workspace)
			if err != nil {
				t.Fatal(err)
			}
			checked, err := integration.loopCheckSnapshot()
			if err != nil {
				t.Fatal(err)
			}
			batch.Integration.checked = &checked
			batch.Plan.ReviewAdapter = &adapter
			batch.Delivery.Publication = "not_attempted"
			batch.Delivery.Capability = &ReviewCapabilityReceipt{Request: ReviewCapabilityRequest{RequestID: "test"}, Result: &ReviewCapabilityResult{TargetID: remote}}
			moved := func() bool {
				head, _ := gitCommand(remote, "rev-parse", batch.Plan.BaseRef)
				return strings.TrimSpace(head) == *batch.Integration.Head
			}
			ctx := newInterruptWhen(t, func() bool {
				data, _ := os.ReadFile(log)
				return strings.Count(string(data), "\n") == tc.requests && (tc.mode == "" || moved())
			})
			if tc.mode != "" {
				go ctx.watch()
			}

			violations := svc.deliverParallelReviews(ctx, LoopInvocation{Timeout: &timeout}, snapshot, batch, source, nil)

			data, _ := os.ReadFile(log)
			if got := strings.Count(string(data), "\n"); got != tc.requests || len(batch.Delivery.Operations) != tc.requests {
				t.Errorf("adapter got %d requests and left %d receipts, want %d", got, len(batch.Delivery.Operations), tc.requests)
			}
			if batch.interrupt == nil || !strings.HasPrefix(batch.interrupt.Message, "the loop was interrupted "+tc.when+": test interrupt") {
				t.Errorf("interrupt = %+v", batch.interrupt)
			}
			if len(violations) != 0 || batch.Delivery.Publication != tc.publication || len(batch.Delivery.PublishedTasks) != 0 || len(batch.Delivery.PendingTasks) != 1 {
				t.Errorf("violations = %+v, delivery = %+v", violations, batch.Delivery)
			}
		})
	}
}

// T-474: a signal to the whole job, such as Ctrl-C or a service stop, can end a
// child before the loop has seen it.
func TestLoopRecognizesChildEndedByJobSignal(t *testing.T) {
	deliverInterrupts(t)
	for name, end := range map[string]string{"SIGINT": "kill -INT $$", "SIGTERM": "kill -TERM $$", "SIGHUP": "kill -HUP $$", "handled SIGINT": "exit 130", "handled SIGTERM": "exit 143", "handled SIGHUP": "exit 129"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			child := writeLoopScript(t, filepath.Join(dir, "child"), `: >marker; `+end)
			// The child reads neither prompt, and only the large one breaks its pipe.
			for _, prompt := range [][]byte{nil, make([]byte, 1<<20)} {
				_ = os.Remove(filepath.Join(dir, "marker"))
				ctx := newInterruptWhen(t, func() bool { return fileExists(filepath.Join(dir, "marker")) })
				execution, err := launchLoopChild(loopChildLaunch{Command: []string{child}, Context: ctx, Prompt: prompt, RepositoryRoot: dir})
				if err != nil || !execution.interrupted() {
					t.Errorf("execution with %d prompt bytes = %+v, %v, want interrupted", len(prompt), execution, err)
				}
			}
		})
	}
}

// T-474: a child that the loop itself terminated for a broken prompt pipe keeps
// that failure, even if it exits like an interrupted one while an interrupt comes.
func TestLoopKeepsPromptFailureWhenInterruptedDuringCleanup(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "marker")
	child := writeLoopScript(t, filepath.Join(dir, "child"), `trap ': >"`+marker+`"; while [ ! -e "`+marker+`.seen" ]; do sleep 0.01; done; exit 143' TERM
exec 0<&-
while :; do sleep 0.01; done`)
	ctx := newInterruptWhen(t, func() bool { return fileExists(marker) })
	go func() {
		ctx.watch()
		_ = os.WriteFile(marker+".seen", nil, 0o600)
	}()

	execution, err := launchLoopChild(loopChildLaunch{Command: []string{child}, Context: ctx, Prompt: make([]byte, 1<<20), RepositoryRoot: dir})

	if err != nil || execution.StdinError == nil || execution.ExitCode == nil || *execution.ExitCode != 143 || execution.interrupted() {
		t.Errorf("execution = %+v, %v, want the prompt failure and not the interrupt", execution, err)
	}
}

// deliverInterrupts lets SIGINT and SIGHUP end the scripts of a test even when the
// test itself was started with them ignored, which they would inherit.
func deliverInterrupts(t *testing.T) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGHUP)
	t.Cleanup(func() { signal.Stop(signals) })
}

// T-474: Ctrl-C also ends the Git command running at that moment. What that Git
// command did not say must not turn into a finding about the repository or task.
func TestLoopInterruptEndsGitCommand(t *testing.T) {
	invocation := LoopInvocation{MaxIterations: 1, Child: []string{"child"}}
	for _, tc := range []struct {
		name string
		git  string // the subcommand that dies once
		run  func(t *testing.T, ctx context.Context, svc *Service, snapshot LoopPreflightSnapshot, batch *ParallelBatch) string
		want string
	}{
		{name: "preflight", git: "symbolic-ref", want: "the loop was interrupted before any task started: test interrupt; preflight ended with: read Git branch: signal: interrupt",
			run: func(t *testing.T, ctx context.Context, svc *Service, _ LoopPreflightSnapshot, _ *ParallelBatch) string {
				_, err := svc.LoopExecute(ctx, invocation)
				return fmt.Sprint(err)
			}},
		{name: "branch read", git: "symbolic-ref", want: "detached false <nil>",
			run: func(t *testing.T, ctx context.Context, svc *Service, _ LoopPreflightSnapshot, _ *ParallelBatch) string {
				git, err := svc.rereadLoopGitSnapshot(ctx)
				return fmt.Sprint("detached ", git.Detached, " ", err)
			}},
		{name: "history of a delivered task", git: "merge-base", want: "descendant true, 1 commits",
			run: func(t *testing.T, ctx context.Context, svc *Service, snapshot LoopPreflightSnapshot, _ *ParallelBatch) string {
				runGit(t, svc.paths.WorktreeRoot, "commit", "--quiet", "--allow-empty", "-m", "delivered")
				git := svc.loopPostflightDelivery(ctx, snapshot, LoopIteration{}, nil)
				return fmt.Sprintf("descendant %t, %d commits", git.Descendant, len(git.Commits))
			}},
		{name: "clone of a worker", git: "clone", want: "interrupted: the loop was interrupted before the child for T-001-ready started: test interrupt; the step ended with: clone worker: signal: interrupt: ; kept false",
			run: func(t *testing.T, ctx context.Context, svc *Service, snapshot LoopPreflightSnapshot, _ *ParallelBatch) string {
				workspace := filepath.Join(t.TempDir(), "worker")
				got := svc.runParallelWorker(ctx, invocation, ParallelPlan{BaseRef: snapshot.Git().Ref, BaseHead: snapshot.Git().Head}, 1, snapshot,
					ParallelWorker{Task: TaskLoopRow{TaskID: "T-001-ready"}, Outcome: "child_failed", Workspace: &workspace}, nil, nil)
				return fmt.Sprintf("%s: %s; kept %t", got.Violations[0].Code, got.Violations[0].Message, got.Workspace != nil)
			}},
		{name: "rollback", git: "reset", want: "candidate failed",
			run: func(t *testing.T, ctx context.Context, svc *Service, snapshot LoopPreflightSnapshot, _ *ParallelBatch) string {
				root := svc.paths.WorktreeRoot
				writeFile(t, filepath.Join(root, "leftover.txt"), "leftover\n")
				return loopParallelRollbackIntegration(ctx, root, snapshot.Git().Head, &ParallelWorker{}, nil, errors.New("candidate failed")).Error()
			}},
		{name: "publication fetch", git: "fetch", want: "child_failed: the loop was interrupted before publication: test interrupt; the step ended with: fetch integration head: signal: interrupt: ",
			run: func(t *testing.T, ctx context.Context, svc *Service, snapshot LoopPreflightSnapshot, batch *ParallelBatch) string {
				var report LoopDiagnostic
				svc.finishParallelDelivery(ctx, snapshot, &report, batch)
				loopParallelFinishInterrupt(ctx, &report, batch)
				if len(report.ProcessViolations) != 1 || len(report.MutationViolations) != 0 {
					return fmt.Sprintf("%+v", report)
				}
				return report.Outcome + ": " + report.ProcessViolations[0].Message
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, snapshot, batch := interruptPublication(t, invocation)
			marker := killGitOnce(t, tc.git)
			ctx := newInterruptWhen(t, func() bool { return fileExists(marker) })

			if got := tc.run(t, ctx, svc, snapshot, batch); got != tc.want {
				t.Errorf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}

// killGitOnce ends the first Git command that has the given argument the way
// Ctrl-C does. The file it returns exists from then on.
func killGitOnce(t *testing.T, argument string) string {
	t.Helper()
	deliverInterrupts(t)
	marker := filepath.Join(t.TempDir(), "marker")
	shimGit(t, argument, `[ -e "`+marker+`" ] || { : >"`+marker+`"; kill -INT $$; }`)
	return marker
}

// shimGit runs script before each Git command that has the given argument.
func shimGit(t *testing.T, argument, script string) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeLoopScript(t, filepath.Join(dir, "git"), `case " $* " in *" `+argument+` "*) `+script+` ;; esac
exec "`+git+`" "$@"`)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// T-470: a failed read must not take back the published commit that the loop saw.
func TestParallelPublicationKeepsObservedHead(t *testing.T) {
	svc, snapshot, batch := interruptPublication(t, LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
	t.Cleanup(func() { testHookParallelPublishAfterFastForward = nil })
	testHookParallelPublishAfterFastForward = func() error {
		writeFile(t, filepath.Join(svc.paths.WorktreeRoot, "stray.txt"), "stray\n")
		seen := filepath.Join(t.TempDir(), "seen")
		shimGit(t, "symbolic-ref", `[ ! -e "`+seen+`" ] || exit 3; : >"`+seen+`"`)
		return nil
	}
	report := loopDiagnosticBase(snapshot, &loopOwnership{})

	svc.finishParallelDelivery(context.Background(), snapshot, &report, batch)

	if report.Git.HeadAfter != *batch.Integration.Head || report.Git.Clean || !strings.Contains(report.NextAction, "Do not retry") {
		t.Errorf("report = %+v, want the fast-forwarded HEAD %s", report, *batch.Integration.Head)
	}
}

// T-470: an unmoved HEAD that was read must not look unread.
func TestParallelBatchReadsUnmovedHeadWithoutHistory(t *testing.T) {
	svc, snapshot, batch := interruptPublication(t, LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
	batch.Integration.AggregatePass = false
	shimGit(t, "merge-base", "exit 128")
	report := loopDiagnosticBase(snapshot, &loopOwnership{})

	svc.finishParallelDelivery(context.Background(), snapshot, &report, batch)

	if !report.Git.Descendant || !report.Git.Clean || len(report.MutationViolations) != 0 {
		t.Errorf("report = %+v, want an unchanged source", report)
	}
}

// T-474: a candidate that repository validation rejects keeps that verdict when
// the interrupt arrives during its replay.
func TestParallelInterruptKeepsInvalidCandidateRejected(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "marker")
	shimGit(t, "cherry-pick", `: >"`+marker+`"`)
	ctx := newInterruptWhen(t, func() bool { return fileExists(marker) })

	batch, _ := integrateParallelFixtures(t, ctx, LoopInvocation{MaxIterations: 1, Child: []string{"child"}},
		[]parallelFixture{{"T-001-ready", map[string]string{"planning/tasks/T-001-ready.md": "---\nid: T-001-ready\ntitle: Ready\nstatus: todo\npriority: high\nspec_ref: specs/v0.1.0.md#missing\ndependencies: []\nupdated_at: \"2026-06-19T00:00:00Z\"\n---\n\n# Ready\n"}}})

	worker := batch.Workers[0]
	if worker.Outcome != "integration_failed" || len(worker.Violations) != 1 || !strings.Contains(worker.Violations[0].Message, "repository validation failed") {
		t.Errorf("worker = %s %+v, want the validation verdict; interrupt = %+v", worker.Outcome, worker.Violations, batch.interrupt)
	}
}

// T-474: so does one whose conflict child succeeded but left an unusable result.
func TestParallelInterruptKeepsConflictResultRejected(t *testing.T) {
	const resolve = "git checkout --quiet --theirs -- first.txt && git add first.txt\n"
	for _, tc := range []struct{ name, child, want string }{
		{"unstaged planning edit", resolve + "echo edited >>planning/tasks/T-002-ready.md", "not staged"},
		// The replace ref shows the original tasks until the clone is rebuilt.
		{"hidden planning edit", resolve + `tasks=$(git rev-parse HEAD:planning/tasks)
echo edited >>planning/tasks/T-002-ready.md; git add planning; tree=$(git write-tree)
git replace "$tree:planning/tasks" "$tasks"; git read-tree "$tree"; git checkout-index --force --all`, "changed: planning/tasks/T-002-ready.md"},
		{"unmerged path", ":", "replay candidate"},
		{"staged markers", "git add first.txt", "conflict markers that Git wrote during the replay: first.txt"},
		{"moved head", resolve + "git -c user.name=Test -c user.email=test@example.com commit --quiet -m moved", "changed bound integration head"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "marker")
			child := writeLoopScript(t, filepath.Join(t.TempDir(), "child"), "cat >/dev/null\n"+tc.child+"\n: >\""+marker+"\"")
			ctx := newInterruptWhen(t, func() bool { return fileExists(marker) })

			batch, _ := integrateParallelFixtures(t, ctx, LoopInvocation{MaxIterations: 1, Child: []string{child}}, []parallelFixture{
				{"T-001-ready", map[string]string{"first.txt": "first"}}, {"T-002-ready", map[string]string{"first.txt": "second"}}})

			worker := batch.Workers[1]
			if worker.Outcome != "integration_failed" || len(worker.Violations) != 1 || !strings.Contains(worker.Violations[0].Message, tc.want) {
				t.Errorf("worker = %s %+v, want %q; interrupt = %+v", worker.Outcome, worker.Violations, tc.want, batch.interrupt)
			}
		})
	}
}

// T-583: when Git fails before it merges, the index lacks the worker's changes,
// so a child could only resolve something that loses them.
func TestParallelReplayFailureWithoutConflictStartsNoChild(t *testing.T) {
	shimGit(t, "cherry-pick", "echo broken driver >&2; exit 1")

	batch, _ := integrateParallelFixtures(t, context.Background(), LoopInvocation{MaxIterations: 1, Child: []string{"true"}},
		[]parallelFixture{{"T-001-ready", map[string]string{"first.txt": "first"}}})

	worker := batch.Workers[0]
	started := slices.ContainsFunc(batch.Integration.Children, func(child ParallelIntegrationChild) bool { return child.Role == "conflict_resolution" })
	if worker.Outcome != "integration_failed" || len(worker.Violations) != 1 || !strings.Contains(worker.Violations[0].Message, "broken driver") || started {
		t.Errorf("worker = %s %+v, children = %+v, want Git's error and no conflict child", worker.Outcome, worker.Violations, batch.Integration.Children)
	}
}

// T-474: a check or conflict child that failed, and then only its output was
// waited for, keeps that failure when the interrupt ends the wait.
func TestParallelInterruptKeepsFailureWithHeldOutput(t *testing.T) {
	for _, failing := range []string{"check", "conflict child"} {
		t.Run(failing, func(t *testing.T) {
			enableEscapeHelper(t)
			shortenLoopChildGrace(t, 100*time.Millisecond)
			path := filepath.Join(t.TempDir(), "program")
			script := writeLoopScript(t, path, escapeWithPipes+"\necho $$ >\"$0.pid\"; exit 7")
			ctx := newInterruptWhen(t, func() bool { return reapedScript(path) })
			go ctx.watch()
			invocation := LoopInvocation{MaxIterations: 1, Child: []string{script}}
			fixtures := []parallelFixture{{"T-001-ready", map[string]string{"first.txt": "first"}}}
			if failing == "check" {
				invocation.Check = script
			} else {
				fixtures = append(fixtures, parallelFixture{"T-002-ready", map[string]string{"first.txt": "second"}})
			}

			batch, violations := integrateParallelFixtures(t, ctx, invocation, fixtures)

			worker := batch.Workers[len(fixtures)-1]
			if worker.Outcome != "integration_failed" || len(worker.Violations) != 1 || batch.interrupt == nil || len(violations) != 1 {
				t.Errorf("worker = %s %+v, interrupt = %+v, violations = %+v, want the failure and the interrupt", worker.Outcome, worker.Violations, batch.interrupt, violations)
			}
		})
	}
}

// T-474: an interrupt that comes before the integration workspace exists leaves
// no path to it in the report, which cleanup would fail on.
func TestParallelInterruptForgetsWorkspaceNeverCreated(t *testing.T) {
	for _, tc := range []struct{ name, git, end string }{{"before the first candidate", "--no-checkout", ":"}, {"during its fetch", "fetch", "kill -INT $$"}} {
		t.Run(tc.name, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "marker")
			deliverInterrupts(t)
			shimGit(t, tc.git, `: >"`+marker+`"; `+tc.end)

			batch, violations := integrateParallelFixtures(t, newInterruptWhen(t, func() bool { return fileExists(marker) }), LoopInvocation{MaxIterations: 1, Child: []string{"child"}},
				[]parallelFixture{{"T-001-ready", map[string]string{"first.txt": "first"}}})

			if batch.interrupt == nil || batch.Integration.Workspace != nil || len(violations) != 0 {
				t.Errorf("interrupt = %v, integration workspace = %v, violations = %+v", batch.interrupt, batch.Integration.Workspace, violations)
			}
		})
	}
}

// T-470: a sequential child that succeeded, and whose held output an interrupt
// then stopped waiting for, is explained by that interrupt. One that failed by
// itself needs no more than its exit code.
func TestLoopExplainsInterruptedWaitForChildOutput(t *testing.T) {
	for _, exit := range []int{0, 7} {
		t.Run(fmt.Sprint("exit ", exit), func(t *testing.T) {
			clearLoopChildEnvironment(t)
			enableEscapeHelper(t)
			repo, svc := loopFixture(t)
			writeTask(t, repo, "T-001-ready", "Ready", "todo", "high", "specs/v0.1.0.md#summary", nil)
			setLoopPolicy(t, repo, "T-001-ready", "allow", "independent work")
			runGit(t, repo, "add", ".")
			runGit(t, repo, "commit", "-m", "allow task")
			path := filepath.Join(t.TempDir(), "child")
			hold := strings.Replace(escapeWithPipes, "exec sleep 5", `i=0; while [ ! -e "$0.release" ] && [ $i -lt 1000 ]; do sleep 0.01; i=$((i+1)); done`, 1)
			child := writeLoopScript(t, path, hold+"\necho $$ >\"$0.pid\"; exit "+strconv.Itoa(exit))
			ctx := newInterruptWhen(t, func() bool { return reapedScript(path) })
			go func() {
				ctx.watch()
				time.Sleep(200 * time.Millisecond) // the loop must see the interrupt before the output ends
				_ = os.WriteFile(path+".release", nil, 0o600)
			}()

			report, err := svc.LoopExecute(ctx, LoopInvocation{MaxIterations: 1, Child: []string{child}})

			if err != nil {
				t.Fatal(err)
			}
			requireLoopReportContract(t, report)
			var process []string
			for _, violation := range report.ProcessViolations {
				process = append(process, violation.Code+": "+violation.Message)
			}
			want := ""
			if exit == 0 {
				want = "interrupted: the loop was interrupted after the child for T-001-ready exited but before its output ended: test interrupt"
			}
			if report.Outcome != "child_failed" || strings.Join(process, "\n") != want || len(report.MutationViolations) != 0 {
				t.Errorf("report = %+v, want process violations %q", report, want)
			}
		})
	}
}

// reapedScript says that the loop has seen the script exit that recorded its PID.
func reapedScript(path string) bool {
	data, _ := os.ReadFile(path + ".pid")
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	return err == nil && errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}
