package taskrail

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// interruptPublication prepares an attested integration clone one commit ahead of
// the source, ready to publish.
func interruptPublication(t *testing.T, invocation LoopInvocation) (*Service, LoopPreflightSnapshot, *ParallelBatch) {
	t.Helper()
	repo, svc := loopFixture(t)
	snapshot, err := svc.LoopPreflight(invocation)
	if err != nil {
		t.Fatal(err)
	}
	plan := ParallelPlan{BaseRef: snapshot.Git().Ref, BaseHead: snapshot.Git().Head}
	root := filepath.Join(t.TempDir(), "integration")
	if err := parallelClone(repo, root, plan.BaseRef, plan.BaseHead, 0); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "candidate.txt"), "candidate\n")
	runGit(t, root, "add", "candidate.txt")
	runGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "candidate")
	head := strings.TrimSpace(gitOutput(t, root, "rev-parse", "HEAD"))
	return svc, snapshot, &ParallelBatch{Plan: plan,
		Workers: []ParallelWorker{{Task: TaskLoopRow{TaskID: "T-001-ready"}, Outcome: "completed_pass", Integrated: true}},
		Integration: ParallelIntegration{AggregatePass: true, Head: &head, Workspace: &root, AcceptedTasks: []string{"T-001-ready"},
			Check:    &ParallelCheck{Head: head, Evidence: LoopCheckEvidence{ExitCode: new(int)}},
			Children: []ParallelIntegrationChild{{Role: "aggregate_gate", BoundHead: head, Outcome: "pass"}}}}
}

// T-470: a batch reports the source as it last saw it. A change is source_drift.
// A failed read is neither that nor a clean source.
func TestParallelBatchReportsSourceAsLastObserved(t *testing.T) {
	const drift, unread = "source_drift", "postflight_evidence_missing"
	dirty := func(t *testing.T, repo string) { writeFile(t, filepath.Join(repo, "stray.txt"), "stray\n") }
	configure := func(t *testing.T, repo string) { runGit(t, repo, "config", "drift.seen", "yes") }
	ignored := func(t *testing.T, repo string) {
		writeFile(t, filepath.Join(repo, ".git", "info", "exclude"), "stray.md\n")
		writeFile(t, filepath.Join(repo, "planning", "stray.md"), "stray\n")
	}
	unreadable := func(t *testing.T, repo string) {
		if err := os.Remove(filepath.Join(repo, ".git", "index")); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name   string
		review bool
		at     string // when the damage happens; empty means during a batch that has nothing to publish
		damage func(*testing.T, string)
		codes  string
		clean  bool
		next   string
	}{
		{name: "local, unchanged", codes: "", clean: true},
		{name: "local, dirty", damage: dirty, codes: drift},
		{name: "local, configuration", damage: configure, codes: drift, clean: true},
		{name: "local, unreadable", damage: unreadable, codes: unread},
		{name: "local, planning file that Git ignores", damage: ignored, codes: drift, clean: true},
		{name: "local, dirty after the fetch", at: "fetch", damage: dirty, codes: drift},
		{name: "local, unreadable after the fetch", at: "fetch", damage: unreadable, codes: unread},
		{name: "local, unreadable after the fast-forward", at: "fast-forward", damage: unreadable, codes: unread + " publish_interrupted", next: "Do not retry"},
		{name: "review, dirty", review: true, damage: dirty, codes: drift},
		{name: "review, configuration", review: true, damage: configure, codes: drift, clean: true},
		{name: "review, unreadable", review: true, damage: unreadable, codes: unread},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, snapshot, batch := interruptPublication(t, LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
			repo := svc.paths.WorktreeRoot
			t.Cleanup(func() { testHookParallelPublishAfterFetch, testHookParallelPublishAfterFastForward = nil, nil })
			switch tc.at {
			case "fetch":
				testHookParallelPublishAfterFetch = func() { tc.damage(t, repo) }
			case "fast-forward":
				testHookParallelPublishAfterFastForward = func() error { tc.damage(t, repo); return nil }
			default:
				batch.Integration.AggregatePass = false
				if tc.damage != nil {
					tc.damage(t, repo)
				}
			}
			report := loopDiagnosticBase(snapshot, &loopOwnership{})

			if tc.review {
				svc.loopParallelFinishReview(context.Background(), snapshot, &report, batch)
			} else {
				svc.finishParallelDelivery(context.Background(), snapshot, &report, batch)
			}

			var codes []string
			for _, violation := range sortedByContractKey(report.MutationViolations, violationOrderKey) {
				codes = append(codes, violation.Code)
			}
			if strings.Join(codes, " ") != tc.codes || report.Outcome != "batch_failed" || !strings.Contains(report.NextAction, tc.next) {
				t.Errorf("report = %+v, want violations %q", report, tc.codes)
			}
			if git := report.Git; git.Clean != tc.clean || git.Descendant == strings.Contains(tc.codes, unread) || git.HeadAfter != snapshot.Git().Head {
				t.Errorf("Git = %+v, want clean %t", git, tc.clean)
			}
		})
	}
}

// interruptOnWait is interrupted as soon as a failure waits for an interrupt.
type interruptOnWait struct {
	context.Context
	interrupt func()
}

func (c interruptOnWait) Done() <-chan struct{} {
	c.interrupt()
	return c.Context.Done()
}

func newInterruptOnWait(also func()) interruptOnWait {
	parent, cancel := context.WithCancelCause(context.Background())
	return interruptOnWait{parent, func() { cancel(errors.New("test interrupt")); also() }}
}

// T-470: a last look that fails must not take back the commit an earlier look saw,
// and names what only it could not read.
func TestParallelBatchKeepsMovedHeadWhenSourceBecomesUnreadable(t *testing.T) {
	for name, ctx := range map[string]context.Context{"uninterrupted": context.Background(), "interrupted": newInterruptOnWait(func() {})} {
		t.Run(name, func(t *testing.T) {
			svc, snapshot, batch := interruptPublication(t, LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
			repo := svc.paths.WorktreeRoot
			report := loopDiagnosticBase(snapshot, &loopOwnership{})
			runGit(t, repo, "commit", "--allow-empty", "-m", "concurrent work")
			moved := strings.TrimSpace(gitOutput(t, repo, "rev-parse", "HEAD"))
			if err := os.RemoveAll(filepath.Join(repo, "specs")); err != nil {
				t.Fatal(err)
			}
			if svc.parallelSourceUnchanged(ctx, snapshot, &report, batch, "before publication") {
				t.Fatal("a moved HEAD counts as unchanged")
			}
			if err := os.Remove(filepath.Join(repo, ".git", "index")); err != nil {
				t.Fatal(err)
			}
			batch.Integration.AggregatePass = false

			svc.finishParallelDelivery(ctx, snapshot, &report, batch)

			if git := report.Git; git.HeadAfter != moved || git.Clean || strings.Join(git.Commits, " ") != moved {
				t.Errorf("Git = %+v, want the commit %s seen earlier and no clean tree", git, moved)
			}
			messages := map[string]string{}
			for _, violation := range report.MutationViolations {
				messages[violation.Code] = violation.Message
			}
			unread := messages["postflight_evidence_missing"]
			if len(report.MutationViolations) != 2 || messages["source_drift"] == "" || strings.Count(unread, "planning inputs: ") != 1 || !strings.Contains(unread, "planning inputs: ") || !strings.Contains(unread, "Git state: ") {
				t.Errorf("violations = %+v, want the change and both failed reads", report.MutationViolations)
			}
		})
	}
}

// T-470: an interrupt ends a batch that published nothing, whether it arrives while
// the loop waits to explain a changed source or after the batch failed by itself.
func TestParallelBatchReportsDriftAndInterrupt(t *testing.T) {
	for _, publish := range []bool{true, false} {
		svc, snapshot, batch := interruptPublication(t, LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
		writeFile(t, filepath.Join(svc.paths.WorktreeRoot, "stray.txt"), "stray\n")
		ctx := newInterruptOnWait(func() {})
		if batch.Integration.AggregatePass = publish; !publish {
			ctx.interrupt()
		}
		report := loopDiagnosticBase(snapshot, &loopOwnership{})

		svc.finishParallelDelivery(ctx, snapshot, &report, batch)
		loopParallelFinishInterrupt(ctx, &report, batch)

		if report.Outcome != "child_failed" || len(report.ProcessViolations) != 1 || report.ProcessViolations[0].Code != "interrupted" ||
			len(report.MutationViolations) != 1 || report.MutationViolations[0].Code != "source_drift" {
			t.Errorf("report with publication %t = %+v, want one interrupt and one source_drift", publish, report)
		}
	}
}

// T-470: only a source that stays changed makes an interrupted publication uncertain.
func TestParallelPublicationLooksAgainAfterInterrupt(t *testing.T) {
	svc, snapshot, batch := interruptPublication(t, LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
	stray := filepath.Join(svc.paths.WorktreeRoot, "stray.txt")
	writeFile(t, stray, "stray\n")
	report := loopDiagnosticBase(snapshot, &loopOwnership{})

	svc.parallelPublicationFailure(newInterruptOnWait(func() { _ = os.Remove(stray) }), snapshot, &report, batch, errors.New("signal: interrupt"))

	if len(report.MutationViolations) != 0 || !report.Git.Clean || batch.interrupt == nil || !strings.Contains(batch.interrupt.Message, "left the source unchanged") {
		t.Errorf("report = %+v, interrupt = %+v, want an unchanged source", report, batch.interrupt)
	}
}

// T-470: looking again must not take back the published commit that an earlier look saw.
func TestParallelPublicationKeepsHeadSeenBeforeInterrupt(t *testing.T) {
	svc, snapshot, batch := interruptPublication(t, LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
	repo := svc.paths.WorktreeRoot
	runGit(t, repo, "commit", "--allow-empty", "-m", "published")
	published := strings.TrimSpace(gitOutput(t, repo, "rev-parse", "HEAD"))
	report := loopDiagnosticBase(snapshot, &loopOwnership{})
	ctx := newInterruptOnWait(func() { _ = os.Remove(filepath.Join(repo, ".git", "index")) })

	svc.parallelPublicationFailure(ctx, snapshot, &report, batch, errors.New("signal: interrupt"))

	if git := report.Git; git.HeadAfter != published || git.Clean || strings.Join(git.Commits, " ") != published {
		t.Errorf("Git = %+v, want the commit %s seen earlier and no clean tree", git, published)
	}
	if !loopViolationReported(report.MutationViolations, "publish_interrupted") || !loopViolationReported(report.MutationViolations, "postflight_evidence_missing") ||
		!strings.Contains(report.NextAction, "Do not retry") {
		t.Errorf("report = %+v, want an uncertain publication and the failed read", report)
	}
}

func TestLoopInputsNameMissingDirectory(t *testing.T) {
	repo, svc := loopFixture(t)
	if err := os.RemoveAll(filepath.Join(repo, "specs")); err != nil {
		t.Fatal(err)
	}
	if _, err := loopInputBytes(svc.paths); err == nil || !strings.HasSuffix(err.Error(), "loop input directory specs is missing") {
		t.Errorf("error = %v, want the missing directory named", err)
	}
}
