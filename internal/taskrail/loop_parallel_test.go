package taskrail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRemoveParallelRootClosesHandleBeforeRemovingDirectory(t *testing.T) {
	parent := t.TempDir()
	path, err := os.MkdirTemp(parent, "taskrail-parallel-")
	if err != nil {
		t.Fatalf("create parallel root: %v", err)
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		t.Fatalf("open parallel root: %v", err)
	}
	owner := parallelWorkspaceOwner{path: path, root: root}
	if err := owner.root.WriteFile(".taskrail-parallel-owner", []byte(path), 0o600); err != nil {
		t.Fatalf("write ownership marker: %v", err)
	}

	if err := removeParallelRoot(owner); err != nil {
		t.Fatalf("removeParallelRoot: %v", err)
	}
	if _, err := owner.root.Lstat("."); err == nil {
		t.Fatal("parallel root handle remained open after removal")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("parallel root remains after removal: %v", err)
	}
}

func TestCleanupParallelWorkspacesClosesRootOnEveryDisposition(t *testing.T) {
	retainedWorkspace := "retained"
	tests := []struct {
		name       string
		retention  string
		batch      ParallelBatch
		badMarker  bool
		wantExists bool
		wantErrors int
	}{
		{name: "retention never", retention: "never"},
		{name: "no retained workspaces", retention: "failure"},
		{name: "retained workspaces", retention: "failure", batch: ParallelBatch{Workers: []ParallelWorker{{Workspace: &retainedWorkspace}}}, wantExists: true},
		{name: "ownership error", retention: "never", badMarker: true, wantExists: true, wantErrors: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parent := t.TempDir()
			path, err := os.MkdirTemp(parent, "taskrail-parallel-")
			if err != nil {
				t.Fatalf("create parallel root: %v", err)
			}
			root, err := os.OpenRoot(path)
			if err != nil {
				t.Fatalf("open parallel root: %v", err)
			}
			owner := parallelWorkspaceOwner{path: path, root: root}
			marker := path
			if tt.badMarker {
				marker = path + "-changed"
			}
			if err := owner.root.WriteFile(".taskrail-parallel-owner", []byte(marker), 0o600); err != nil {
				t.Fatalf("write ownership marker: %v", err)
			}

			violations := (&Service{}).cleanupParallelWorkspaces(owner, tt.retention, &tt.batch)
			if len(violations) != tt.wantErrors {
				t.Fatalf("cleanup violations = %+v, want %d", violations, tt.wantErrors)
			}
			for _, violation := range violations {
				if violation.Code != "cleanup_failed" {
					t.Fatalf("cleanup violation = %+v, want cleanup_failed", violation)
				}
			}
			if tt.badMarker && !strings.Contains(violations[0].Message, "ownership marker does not match") {
				t.Fatalf("ownership violation = %+v", violations[0])
			}
			if _, err := owner.root.Lstat("."); err == nil {
				t.Fatal("parallel root handle remained open after cleanup")
			}
			_, err = os.Stat(path)
			if tt.wantExists && err != nil {
				t.Fatalf("retained parallel root: %v", err)
			}
			if !tt.wantExists && !os.IsNotExist(err) {
				t.Fatalf("parallel root remains after cleanup: %v", err)
			}
		})
	}
}

func TestParallelCloneUsesShallowTransportClone(t *testing.T) {
	repo, _ := loopFixture(t)
	clone := filepath.Join(t.TempDir(), "worker")
	ref, err := gitCommand(repo, "symbolic-ref", "HEAD")
	if err != nil {
		t.Fatalf("read fixture ref: %v", err)
	}

	head, err := gitCommand(repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("read fixture HEAD: %v", err)
	}
	if err := parallelClone(repo, clone, strings.TrimSpace(ref), strings.TrimSpace(head), 1); err != nil {
		t.Fatalf("parallelClone: %v", err)
	}
	shallow, err := gitCommand(clone, "rev-parse", "--is-shallow-repository")
	if err != nil {
		t.Fatalf("inspect shallow clone: %v", err)
	}
	if strings.TrimSpace(shallow) != "true" {
		t.Fatalf("is-shallow-repository = %q, want true", shallow)
	}
	if head, err := gitCommand(clone, "rev-parse", "HEAD"); err != nil || strings.TrimSpace(head) == "" {
		t.Fatalf("clone has no checked-out HEAD: %q, %v", head, err)
	}
}

func TestFrozenTaskNumericMaximumIgnoresNonTaskMarkdown(t *testing.T) {
	_, svc := loopFixture(t)
	snapshot := LoopPreflightSnapshot{inputs: map[string][]byte{
		"planning/tasks/T-009-task.md": []byte("---\nid: T-009-task\n---\n"),
		"specs/v0.5.0.md":              []byte("---\nid: T-999-not-a-task\n---\n"),
	}}
	if got := svc.frozenTaskNumericMaximum(snapshot); got != 9 {
		t.Fatalf("frozen task numeric maximum = %d, want 9", got)
	}
}

func TestLoopExecuteDeliversParallelCloneBatch(t *testing.T) {
	clearLoopChildEnvironment(t)
	repo, svc := loopFixture(t)
	writeTask(t, repo, "T-001-ready", "First", "todo", "high", "specs/v0.1.0.md#summary", nil)
	writeTask(t, repo, "T-002-ready", "Second", "todo", "medium", "specs/v0.1.0.md#summary", nil)
	setLoopPolicy(t, repo, "T-001-ready", "allow", "independent work")
	setLoopPolicy(t, repo, "T-002-ready", "allow", "independent work")
	writeTask(t, repo, "T-003-ready", "Third", "todo", "low", "specs/v0.1.0.md#summary", nil)
	setLoopPolicy(t, repo, "T-003-ready", "allow", "independent work")
	// The report of this failure stays in the source, while the report of the
	// later pass exists only in the worker clone (T-491).
	reworkTask(t, svc, "T-001-ready")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "allow parallel tasks")

	binary := buildTaskrailExecutable(t)
	previous := loopExecutablePath
	loopExecutablePath = func() (string, error) { return binary, nil }
	t.Cleanup(func() { loopExecutablePath = previous })
	t.Setenv("GO_WANT_LOOP_CHILD", "1")
	t.Setenv("LOOP_CHILD_MANUAL_TEST", "1") // evidence that the commit lacks must not stop a worker (T-647)
	isolatedConfig := t.TempDir()
	t.Setenv("HOME", isolatedConfig)
	t.Setenv("USERPROFILE", isolatedConfig)
	t.Setenv("XDG_CONFIG_HOME", isolatedConfig)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(isolatedConfig, "missing-global-config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	helper, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve test helper: %v", err)
	}
	child := []string{helper, "-test.run=^TestLoopLaunchChildHelper$", "--", "parallel-worker", filepath.Join(t.TempDir(), "unused")}

	report, err := svc.LoopExecute(context.Background(), LoopInvocation{MaxIterations: 2, Parallel: 2, Check: passingLoopCheck(t), Child: child})
	if err != nil {
		t.Fatalf("LoopExecute: %v", err)
	}
	if report.Outcome != "batch_pass" || report.Parallel == nil || len(report.Parallel.Delivery.PublishedTasks) != 2 {
		encoded, _ := json.MarshalIndent(report, "", "  ")
		t.Fatalf("parallel report = %s", encoded)
	}
	if report.LastIteration != nil || report.Parallel.Integration.Head == nil {
		t.Fatalf("parallel diagnostic shape = %+v", report)
	}
	repair, err := svc.Repair(RepairInput{})
	if err != nil || len(repair.BodyDiff) != 0 {
		t.Fatalf("published state needs reprojection: %+v, %v", repair, err)
	}
	if validation, err := svc.Validate(); err != nil || !validation.Valid || !report.Validation.Valid {
		t.Fatalf("published validation = %+v, %v; reported %+v", validation, err, report.Validation)
	}
	if report.RemainingTask == nil || report.RemainingTask.TaskID != "T-003-ready" {
		t.Fatalf("remaining task = %+v, want T-003-ready", report.RemainingTask)
	}
	if _, err := svc.LoopPreflight(LoopInvocation{MaxIterations: 1, Child: child}); err != nil {
		t.Fatalf("next loop refused: %v", err)
	}
	for _, worker := range report.Parallel.Workers {
		if worker.IntegratedCommit == nil {
			t.Fatalf("worker has no integration commit: %+v", worker)
		}
		clone := filepath.Join(t.TempDir(), "integrated")
		runGit(t, repo, "clone", "--no-local", repo, clone)
		runGit(t, clone, "checkout", "--detach", *worker.IntegratedCommit)
		integrated, err := NewService(clone)
		if err != nil {
			t.Fatal(err)
		}
		repair, err := integrated.Repair(RepairInput{})
		if err != nil || len(repair.BodyDiff) != 0 {
			t.Fatalf("integration commit %s needs reprojection: %+v, %v", *worker.IntegratedCommit, repair, err)
		}
		if status, err := gitCommand(clone, "status", "--porcelain"); err != nil || status != "" {
			t.Fatalf("integration commit inspection dirtied clone: %s, %v", status, err)
		}
	}
	children := report.Parallel.Integration.Children
	if len(children) != 1 || children[0].Role != "aggregate_gate" || children[0].Outcome != "pass" ||
		children[0].BoundHead != *report.Parallel.Integration.Head || children[0].TaskID != nil ||
		children[0].CandidateHead != nil || children[0].WorkerEvidenceSHA256 != nil ||
		children[0].Prompt.ID != "loop-integration" || len(children[0].AffectedChecks) == 0 {
		encoded, _ := json.MarshalIndent(report.Parallel.Integration, "", "  ")
		t.Fatalf("parallel integration evidence = %s", encoded)
	}
	metadata, err := gitCommand(repo, "show", "-s", "--format=%an%x00%ae%x00%aI%x00%cn%x00%ce%x00%cI%x00%B", *report.Parallel.Integration.Head)
	if err != nil {
		t.Fatalf("read integrated metadata: %v", err)
	}
	fields := strings.SplitN(strings.TrimSpace(metadata), "\x00", 7)
	if len(fields) != 7 {
		t.Fatalf("integrated metadata fields = %q", fields)
	}
	if fields[0] != "Parallel Worker" || fields[1] != "parallel-worker@example.com" ||
		fields[3] != "Parallel Worker" || fields[4] != "parallel-worker@example.com" {
		t.Fatalf("integrated author/committer identity = %q", fields[:6])
	}
	wantTimestamp := time.Date(2001, time.February, 3, 4, 5, 6, 0, time.UTC)
	for _, field := range []int{2, 5} {
		got, err := time.Parse(time.RFC3339, fields[field])
		if err != nil || !got.Equal(wantTimestamp) {
			t.Fatalf("integrated timestamp %q = %v, %v; want %v", fields[field], got, err, wantTimestamp)
		}
	}
	if fields[6] != "complete T-002-ready" {
		t.Fatalf("integrated commit message = %q", fields[6])
	}
	for _, taskID := range []string{"T-001-ready", "T-002-ready"} {
		tasks, err := svc.loadTasks()
		task, found := taskByIDFromSlice(tasks, taskID)
		if err != nil || !found || task.Frontmatter.Status != "completed" {
			t.Fatalf("task %s after parallel delivery = %+v, %v", taskID, task, err)
		}
	}
}

func TestParallelAggregateRejectsGitConfigurationMutation(t *testing.T) {
	clearLoopChildEnvironment(t)
	t.Setenv("GO_WANT_LOOP_CHILD", "1")
	repo, _ := loopFixture(t)
	helper, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve test helper: %v", err)
	}
	svc := newTestService(t, repo, time.Date(2026, 8, 22, 12, 0, 0, 0, time.UTC))
	snapshot, err := svc.LoopPreflight(LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	accepted, violations := svc.runParallelAggregateChild(context.Background(), LoopInvocation{Child: []string{helper, "-test.run=^TestLoopLaunchChildHelper$", "--", "mutate-git-config", filepath.Join(t.TempDir(), "record")}}, snapshot, parallelCloneOf(t, repo), &ParallelBatch{}, nil, nil)
	if accepted || !hasLoopIntegrityCode(violations, "git_config_changed") {
		t.Fatalf("parallel aggregate = accepted:%t violations:%+v, want Git configuration rejection", accepted, violations)
	}
}

func TestParallelAggregateCodesChildRejections(t *testing.T) {
	clearLoopChildEnvironment(t)
	t.Setenv("GO_WANT_LOOP_CHILD", "1")
	helper := func(mode string) []string {
		return []string{os.Args[0], "-test.run=^TestLoopLaunchChildHelper$", "--", mode, filepath.Join(t.TempDir(), "record")}
	}
	for name, tc := range map[string]struct {
		child  []string
		reason string
	}{
		"worktree mutation":         {child: helper("mutate-worktree"), reason: "worktree content"},
		"ignored worktree mutation": {child: helper("mutate-ignored-worktree"), reason: "worktree content"},
		"failed child":              {child: []string{"git", "not-a-command"}, reason: "did not pass"},
		"missing executable":        {child: []string{"./missing-child"}, reason: "missing-child"},
	} {
		t.Run(name, func(t *testing.T) {
			repo, svc := loopFixture(t)
			writeFile(t, filepath.Join(repo, ".gitignore"), "aggregate-ignored.txt\n")
			runGit(t, repo, "add", ".")
			runGit(t, repo, "commit", "-m", "ignore aggregate evidence")
			snapshot, err := svc.LoopPreflight(LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
			if err != nil {
				t.Fatalf("preflight: %v", err)
			}
			var batch ParallelBatch
			accepted, violations := svc.runParallelAggregateChild(context.Background(), LoopInvocation{Child: tc.child}, snapshot, parallelCloneOf(t, repo), &batch, nil, nil)
			if accepted || !hasLoopIntegrityCode(violations, "integration_failed") || !strings.Contains(violations[0].Message, tc.reason) {
				t.Fatalf("parallel aggregate = accepted:%t violations:%+v, want coded rejection naming %q", accepted, violations, tc.reason)
			}
			children := batch.Integration.Children
			if len(children) != 1 || children[0].Prompt.RenderedSHA256 == "" || children[0].Child.Signal != nil {
				t.Fatalf("recorded children = %+v, want one with a rendered prompt and no signal", children)
			}
		})
	}
}

func TestParallelAggregateAllowsTrackedSymlink(t *testing.T) {
	clearLoopChildEnvironment(t)
	t.Setenv("GO_WANT_LOOP_CHILD", "1")
	repo, svc := loopFixture(t)
	writeFile(t, filepath.Join(repo, "target.txt"), "target\n")
	if err := os.Symlink("target.txt", filepath.Join(repo, "link.txt")); err != nil {
		t.Skipf("create tracked symlink: %v", err)
	}
	runGit(t, repo, "add", "target.txt", "link.txt")
	runGit(t, repo, "commit", "-m", "add tracked symlink")
	helper, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve test helper: %v", err)
	}
	snapshot, err := svc.LoopPreflight(LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	accepted, _ := svc.runParallelAggregateChild(context.Background(), LoopInvocation{Child: []string{helper, "-test.run=^TestLoopLaunchChildHelper$", "--", "observe", filepath.Join(t.TempDir(), "record")}}, snapshot, parallelCloneOf(t, repo), &ParallelBatch{}, nil, nil)
	if !accepted {
		t.Fatal("parallel aggregate rejected unchanged tracked symlink")
	}
}

func TestFinishParallelDeliveryRefusesUnattestedAggregateHead(t *testing.T) {
	repo, svc := loopFixture(t)
	snapshot, err := svc.LoopPreflight(LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	ref, err := gitCommand(repo, "symbolic-ref", "HEAD")
	if err != nil {
		t.Fatalf("read source ref: %v", err)
	}
	base, err := gitCommand(repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("read source head: %v", err)
	}
	integration := filepath.Join(t.TempDir(), "integration")
	if err := parallelClone(repo, integration, strings.TrimSpace(ref), strings.TrimSpace(base), 0); err != nil {
		t.Fatalf("clone integration: %v", err)
	}
	writeFile(t, filepath.Join(integration, "candidate.txt"), "candidate\n")
	runGit(t, integration, "add", "candidate.txt")
	runGit(t, integration, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "candidate")
	target, err := gitCommand(integration, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("read integration head: %v", err)
	}
	target = strings.TrimSpace(target)
	diagnostic := LoopDiagnostic{}
	batch := ParallelBatch{Integration: ParallelIntegration{AggregatePass: true, Head: &target, Workspace: &integration}}

	svc.finishParallelDelivery(context.Background(), snapshot, &diagnostic, &batch)

	if !hasLoopIntegrityCode(diagnostic.MutationViolations, "aggregate_unattested") {
		t.Fatalf("delivery violations = %+v, want aggregate attestation refusal", diagnostic.MutationViolations)
	}
	if head, err := gitCommand(repo, "rev-parse", "HEAD"); err != nil || strings.TrimSpace(head) != strings.TrimSpace(base) {
		t.Fatalf("source head after unattested publication = %q, %v; want %q", head, err, base)
	}
}

func TestFinishParallelDeliveryRefusesSourceDriftAfterFetch(t *testing.T) {
	repo, svc := loopFixture(t)
	snapshot, err := svc.LoopPreflight(LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	ref, err := gitCommand(repo, "symbolic-ref", "HEAD")
	if err != nil {
		t.Fatalf("read source ref: %v", err)
	}
	base, err := gitCommand(repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("read source head: %v", err)
	}
	integration := filepath.Join(t.TempDir(), "integration")
	if err := parallelClone(repo, integration, strings.TrimSpace(ref), strings.TrimSpace(base), 0); err != nil {
		t.Fatalf("clone integration: %v", err)
	}
	writeFile(t, filepath.Join(integration, "candidate.txt"), "candidate\n")
	runGit(t, integration, "add", "candidate.txt")
	runGit(t, integration, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "candidate")
	target, err := gitCommand(integration, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("read integration head: %v", err)
	}
	target = strings.TrimSpace(target)
	testHookParallelPublishAfterFetch = func() {
		writeFile(t, filepath.Join(repo, "source-drift.txt"), "drift\n")
	}
	t.Cleanup(func() { testHookParallelPublishAfterFetch = nil })
	diagnostic := LoopDiagnostic{}
	batch := ParallelBatch{Integration: ParallelIntegration{AggregatePass: true, Head: &target, Workspace: &integration,
		Check:    &ParallelCheck{Head: target, Evidence: LoopCheckEvidence{ExitCode: new(int)}},
		Children: []ParallelIntegrationChild{{Role: "aggregate_gate", BoundHead: target, Outcome: "pass"}}}}

	svc.finishParallelDelivery(context.Background(), snapshot, &diagnostic, &batch)

	if !hasLoopIntegrityCode(diagnostic.MutationViolations, "source_drift") {
		t.Fatalf("delivery violations = %+v, want source drift refusal", diagnostic.MutationViolations)
	}
	if diagnostic.Git.HeadAfter != strings.TrimSpace(base) || diagnostic.Git.Clean {
		t.Fatalf("source drift Git evidence = %+v", diagnostic.Git)
	}
	if head, err := gitCommand(repo, "rev-parse", "HEAD"); err != nil || strings.TrimSpace(head) != strings.TrimSpace(base) {
		t.Fatalf("source head after source drift = %q, %v; want %q", head, err, base)
	}
	if _, err := svc.LoopPreflight(LoopInvocation{MaxIterations: 1, Child: []string{"child"}}); err == nil {
		t.Fatal("retry accepted source drift left during refused publication")
	}
}

// T-432: the result file requires a ref and a commit list even when the source
// ended detached on a commit that does not descend from the base.
func TestParallelObservedGitDiagnosticOfRewrittenDetachedSource(t *testing.T) {
	repo, svc := loopFixture(t)
	snapshot, err := svc.LoopPreflight(LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
	if err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "checkout", "--quiet", "--detach")
	runGit(t, repo, "commit", "--quiet", "--amend", "-m", "rewritten")
	var diagnostic LoopDiagnostic
	svc.reportParallelSource(context.Background(), snapshot, &diagnostic)
	got := diagnostic.Git
	if got.Ref != snapshot.Git().Ref || got.HeadAfter == got.HeadBefore || got.Descendant || got.Commits == nil || len(got.Commits) != 0 {
		t.Fatalf("rewritten source evidence = %+v", got)
	}
}

func TestFinishParallelDeliveryReportsInterruptedFastForwardForConservativeRecovery(t *testing.T) {
	repo, svc := loopFixture(t)
	snapshot, err := svc.LoopPreflight(LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	ref, err := gitCommand(repo, "symbolic-ref", "HEAD")
	if err != nil {
		t.Fatalf("read source ref: %v", err)
	}
	base, err := gitCommand(repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("read source head: %v", err)
	}
	integration := filepath.Join(t.TempDir(), "integration")
	if err := parallelClone(repo, integration, strings.TrimSpace(ref), strings.TrimSpace(base), 0); err != nil {
		t.Fatalf("clone integration: %v", err)
	}
	writeFile(t, filepath.Join(integration, "candidate.txt"), "candidate\n")
	runGit(t, integration, "add", "candidate.txt")
	runGit(t, integration, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "candidate")
	target, err := gitCommand(integration, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("read integration head: %v", err)
	}
	target = strings.TrimSpace(target)
	testHookParallelPublishAfterFastForward = func() error { return errors.New("simulated interruption") }
	t.Cleanup(func() { testHookParallelPublishAfterFastForward = nil })
	diagnostic := LoopDiagnostic{}
	batch := ParallelBatch{Integration: ParallelIntegration{AggregatePass: true, Head: &target, Workspace: &integration,
		Check:    &ParallelCheck{Head: target, Evidence: LoopCheckEvidence{ExitCode: new(int)}},
		Children: []ParallelIntegrationChild{{Role: "aggregate_gate", BoundHead: target, Outcome: "pass"}}}}

	svc.finishParallelDelivery(context.Background(), snapshot, &diagnostic, &batch)

	if !hasLoopIntegrityCode(diagnostic.MutationViolations, "publish_interrupted") || !strings.Contains(diagnostic.NextAction, "Do not retry") {
		t.Fatalf("interrupted publication diagnostic = %+v", diagnostic)
	}
	if diagnostic.Git.HeadAfter != target || !diagnostic.Git.Clean || diagnostic.Git.Ref != strings.TrimSpace(ref) {
		t.Fatalf("interrupted publication Git evidence = %+v", diagnostic.Git)
	}
	if head, err := gitCommand(repo, "rev-parse", "HEAD"); err != nil || strings.TrimSpace(head) != target {
		t.Fatalf("source head after interrupted publication = %q, %v; want %q", head, err, target)
	}
}

func TestFinishParallelDeliveryTreatsDirtyBaseHeadAsInterrupted(t *testing.T) {
	repo, svc := loopFixture(t)
	snapshot, err := svc.LoopPreflight(LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	ref, err := gitCommand(repo, "symbolic-ref", "HEAD")
	if err != nil {
		t.Fatalf("read source ref: %v", err)
	}
	base, err := gitCommand(repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("read source head: %v", err)
	}
	integration := filepath.Join(t.TempDir(), "integration")
	if err := parallelClone(repo, integration, strings.TrimSpace(ref), strings.TrimSpace(base), 0); err != nil {
		t.Fatalf("clone integration: %v", err)
	}
	writeFile(t, filepath.Join(integration, "candidate.txt"), "candidate\n")
	runGit(t, integration, "add", "candidate.txt")
	runGit(t, integration, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "candidate")
	target, err := gitCommand(integration, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("read integration head: %v", err)
	}
	target = strings.TrimSpace(target)
	testHookParallelPublishBeforeFastForward = func() error {
		writeFile(t, filepath.Join(repo, "partial-checkout.txt"), "partial\n")
		return errors.New("simulated partial checkout")
	}
	t.Cleanup(func() { testHookParallelPublishBeforeFastForward = nil })
	diagnostic := LoopDiagnostic{}
	batch := ParallelBatch{Integration: ParallelIntegration{AggregatePass: true, Head: &target, Workspace: &integration,
		Check:    &ParallelCheck{Head: target, Evidence: LoopCheckEvidence{ExitCode: new(int)}},
		Children: []ParallelIntegrationChild{{Role: "aggregate_gate", BoundHead: target, Outcome: "pass"}}}}

	svc.finishParallelDelivery(context.Background(), snapshot, &diagnostic, &batch)

	if !hasLoopIntegrityCode(diagnostic.MutationViolations, "publish_interrupted") || !strings.Contains(diagnostic.NextAction, "Do not retry") {
		t.Fatalf("base-head interruption diagnostic = %+v", diagnostic)
	}
	if diagnostic.Git.HeadAfter != strings.TrimSpace(base) || diagnostic.Git.Clean {
		t.Fatalf("base-head interruption Git evidence = %+v", diagnostic.Git)
	}
}

func TestParallelIntegrationChildRejectsGitConfigurationMutation(t *testing.T) {
	clearLoopChildEnvironment(t)
	t.Setenv("GO_WANT_LOOP_CHILD", "1")
	repo, svc := loopFixture(t)
	writeTask(t, repo, "T-001-ready", "Ready", "todo", "high", "specs/v0.1.0.md#summary", nil)
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "add ready task")
	helper, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve test helper: %v", err)
	}
	worker := &ParallelWorker{Task: TaskLoopRow{TaskID: "T-001-ready"}, CandidateHead: stringPtr("candidate"), Workspace: &repo}
	binding, err := parallelConflictBinding(repo, worker)
	if err != nil {
		t.Fatalf("bind conflict child: %v", err)
	}
	snapshot, err := svc.LoopPreflight(LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	_, err = svc.runParallelIntegrationChild(context.Background(), LoopInvocation{Child: []string{helper, "-test.run=^TestLoopLaunchChildHelper$", "--", "mutate-git-config", filepath.Join(t.TempDir(), "record")}}, snapshot, repo, worker, binding, nil, nil)
	if !errors.Is(err, errLoopGitConfigChanged) {
		t.Fatalf("integration child error = %v, want Git configuration rejection", err)
	}
}

func TestParallelIntegrationBindingRejectsStaleWorkerEvidence(t *testing.T) {
	repo, _ := loopFixture(t)
	worker := &ParallelWorker{Task: TaskLoopRow{TaskID: "T-001-ready"}, CandidateHead: stringPtr("candidate"), Workspace: &repo}
	binding, err := parallelConflictBinding(repo, worker)
	if err != nil {
		t.Fatalf("bind conflict child: %v", err)
	}
	worker.CandidateHead = stringPtr("different-candidate")
	if err := validateParallelIntegrationBinding(repo, worker, binding); err == nil {
		t.Fatal("stale worker evidence was accepted")
	}
}

func TestParallelIntegrationChildRecordsSuccessfulConflictBinding(t *testing.T) {
	clearLoopChildEnvironment(t)
	t.Setenv("GO_WANT_LOOP_CHILD", "1")
	repo, svc := loopFixture(t)
	writeTask(t, repo, "T-001-ready", "Ready", "todo", "high", "specs/v0.1.0.md#summary", nil)
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "add ready task")
	worker := &ParallelWorker{Task: TaskLoopRow{TaskID: "T-001-ready"}, CandidateHead: stringPtr("candidate"), Workspace: &repo}
	binding, err := parallelConflictBinding(repo, worker)
	if err != nil {
		t.Fatalf("bind conflict child: %v", err)
	}
	snapshot, err := svc.LoopPreflight(LoopInvocation{MaxIterations: 1, Child: []string{"child"}})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	helper, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve test helper: %v", err)
	}
	child, err := svc.runParallelIntegrationChild(context.Background(), LoopInvocation{Child: []string{helper, "-test.run=^TestLoopLaunchChildHelper$", "--", "observe", filepath.Join(t.TempDir(), "record")}}, snapshot, repo, worker, binding, nil, nil)
	if err != nil || child.Outcome != "pass" || child.Prompt.ID != "loop-integration" || child.TaskID == nil ||
		child.CandidateHead == nil || child.WorkerEvidenceSHA256 == nil || child.Child.ExitCode == nil || *child.Child.ExitCode != 0 {
		t.Fatalf("successful conflict child = %+v, %v", child, err)
	}
}

func TestParallelIntegrationBindingRejectsStaleBoundHead(t *testing.T) {
	repo, _ := loopFixture(t)
	worker := &ParallelWorker{Task: TaskLoopRow{TaskID: "T-001-ready"}, CandidateHead: stringPtr("candidate"), Workspace: &repo}
	binding, err := parallelConflictBinding(repo, worker)
	if err != nil {
		t.Fatalf("bind conflict child: %v", err)
	}
	writeFile(t, filepath.Join(repo, "head-drift.txt"), "drift\n")
	runGit(t, repo, "add", "head-drift.txt")
	runGit(t, repo, "commit", "-m", "advance integration head")
	if err := validateParallelIntegrationBinding(repo, worker, binding); err == nil {
		t.Fatal("stale integration head was accepted")
	}
}

func TestParallelIntegrationStopsAfterGitConfigurationMutation(t *testing.T) {
	helper, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve test helper: %v", err)
	}
	record := filepath.Join(t.TempDir(), "record")
	batch, violations := integrateConflictWithChild(t, LoopInvocation{MaxIterations: 1, Child: []string{helper, "-test.run=^TestLoopLaunchChildHelper$", "--", "mutate-git-config", record}})
	if !hasLoopIntegrityCode(violations, "git_config_changed") {
		t.Fatalf("integration = %+v, violations = %+v, want configuration rejection", batch.Integration, violations)
	}
	if launches := string(readBytes(t, record+".launches")); launches != "1" {
		t.Fatalf("child launches = %q, want conflict child only", launches)
	}
	children := batch.Integration.Children
	if len(children) != 1 || children[0].Role != "conflict_resolution" || children[0].Outcome != "fail" ||
		children[0].TaskID == nil || *children[0].TaskID != "T-002-ready" || children[0].CandidateHead == nil ||
		children[0].WorkerEvidenceSHA256 == nil || children[0].Prompt.ID != "loop-integration" {
		encoded, _ := json.MarshalIndent(batch.Integration, "", "  ")
		t.Fatalf("conflict integration evidence = %s", encoded)
	}
}

// integrateConflictWithChild integrates one clean and one conflicting candidate,
// and requires that a failure stops the batch before the aggregate child.
func integrateConflictWithChild(t *testing.T, invocation LoopInvocation) (ParallelBatch, []MachineViolation) {
	t.Helper()
	clearLoopChildEnvironment(t)
	t.Setenv("GO_WANT_LOOP_CHILD", "1")
	repo, svc := loopFixture(t)
	writeTask(t, repo, "T-001-ready", "First", "todo", "high", "specs/v0.1.0.md#summary", nil)
	writeTask(t, repo, "T-002-ready", "Second", "todo", "medium", "specs/v0.1.0.md#summary", nil)
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "add conflict tasks")
	writeFile(t, filepath.Join(repo, "conflict.txt"), "base\n")
	runGit(t, repo, "add", "conflict.txt")
	runGit(t, repo, "commit", "-m", "base conflict")
	ref, err := gitCommand(repo, "symbolic-ref", "HEAD")
	if err != nil {
		t.Fatalf("read source ref: %v", err)
	}
	base, err := gitCommand(repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("read source head: %v", err)
	}
	workerRoot := filepath.Join(t.TempDir(), "worker")
	firstWorkerRoot := filepath.Join(t.TempDir(), "first-worker")
	if err := parallelClone(repo, firstWorkerRoot, strings.TrimSpace(ref), strings.TrimSpace(base), 0); err != nil {
		t.Fatalf("clone first worker: %v", err)
	}
	runGit(t, firstWorkerRoot, "config", "user.email", "test@example.com")
	runGit(t, firstWorkerRoot, "config", "user.name", "Test")
	writeFile(t, filepath.Join(firstWorkerRoot, "first.txt"), "first\n")
	runGit(t, firstWorkerRoot, "add", "first.txt")
	runGit(t, firstWorkerRoot, "commit", "-m", "first worker")
	firstCandidate, err := gitCommand(firstWorkerRoot, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("read first worker head: %v", err)
	}
	if err := parallelClone(repo, workerRoot, strings.TrimSpace(ref), strings.TrimSpace(base), 0); err != nil {
		t.Fatalf("clone worker: %v", err)
	}
	runGit(t, workerRoot, "config", "user.email", "test@example.com")
	runGit(t, workerRoot, "config", "user.name", "Test")
	writeFile(t, filepath.Join(workerRoot, "conflict.txt"), "worker\n")
	runGit(t, workerRoot, "add", "conflict.txt")
	runGit(t, workerRoot, "commit", "-m", "worker conflict")
	candidate, err := gitCommand(workerRoot, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("read worker head: %v", err)
	}
	writeFile(t, filepath.Join(repo, "conflict.txt"), "source\n")
	runGit(t, repo, "add", "conflict.txt")
	runGit(t, repo, "commit", "-m", "source conflict")
	head, err := gitCommand(repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("read source head after conflict: %v", err)
	}
	batch := ParallelBatch{Workers: []ParallelWorker{
		{Task: TaskLoopRow{TaskID: "T-001-ready"}, Outcome: "completed_pass", CandidateHead: stringPtr(strings.TrimSpace(firstCandidate)), CandidateCommit: stringPtr(strings.TrimSpace(firstCandidate)), Workspace: &firstWorkerRoot},
		{Task: TaskLoopRow{TaskID: "T-002-ready"}, Outcome: "completed_pass", CandidateHead: stringPtr(strings.TrimSpace(candidate)), CandidateCommit: stringPtr(strings.TrimSpace(candidate)), Workspace: &workerRoot},
	}}
	plan := ParallelPlan{BaseRef: strings.TrimSpace(ref), BaseHead: strings.TrimSpace(head), Workspace: ParallelWorkspace{Root: t.TempDir()}}
	aggregateLaunched := false
	testHookBeforeParallelAggregate = func() { aggregateLaunched = true }
	t.Cleanup(func() { testHookBeforeParallelAggregate = nil })
	snapshot, err := svc.LoopPreflight(invocation)
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	violations := svc.integrateParallelWorkers(context.Background(), invocation, snapshot, plan, filepath.Join(t.TempDir(), "integration"), &batch, nil, nil)
	if batch.Integration.AggregatePass {
		t.Fatalf("integration = %+v, violations = %+v, want stopped integration", batch.Integration, violations)
	}
	if aggregateLaunched {
		t.Fatal("integration launched aggregate validation after a failed candidate")
	}
	return batch, violations
}

func TestCanonicalParallelRootResolvesSymlinkedParent(t *testing.T) {
	realParent := t.TempDir()
	aliasParent := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(realParent, aliasParent); err != nil {
		t.Skipf("create parent symlink: %v", err)
	}
	original, err := os.MkdirTemp(aliasParent, "taskrail-parallel-")
	if err != nil {
		t.Fatalf("create parallel root: %v", err)
	}
	canonical, err := canonicalParallelRoot(original)
	if err != nil {
		t.Fatalf("canonicalize parallel root: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(canonical) })
	want, err := filepath.EvalSymlinks(original)
	if err != nil {
		t.Fatalf("resolve expected parallel root: %v", err)
	}
	if canonical != want {
		t.Fatalf("canonical parallel root = %q, want %q", canonical, want)
	}
	worker := filepath.Join(canonical, "worker-01")
	rel, err := filepath.Rel(canonical, worker)
	if err != nil || rel != "worker-01" {
		t.Fatalf("canonical worker containment = %q, %v", rel, err)
	}
}

func buildTaskrailExecutable(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve module root: %v", err)
	}
	binary := filepath.Join(t.TempDir(), "taskrail")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	command := exec.Command("go", "build", "-o", binary, "./cmd/taskrail")
	command.Dir = root
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build taskrail: %v\n%s", err, output)
	}
	return binary
}

// writeParallelConflictLeftovers leaves files beside a staged resolution.
func writeParallelConflictLeftovers(conflictMode string) error {
	switch conflictMode {
	case "git-state":
		hook := []byte("#!/bin/sh\necho hooked >hooked.txt; git add hooked.txt\n")
		return errors.Join(os.MkdirAll(filepath.Join(".git", "hooks"), 0o700),
			os.WriteFile(filepath.Join(".git", "hooks", "pre-commit"), hook, 0o700),
			exec.Command("git", "fetch", "--quiet", ".", "HEAD").Run(),
			exec.Command("git", "replace", "HEAD", "HEAD^").Run())
	case "invalid":
		return os.WriteFile(filepath.Join("planning", "AUTONOMY.tsv"), []byte("legacy\n"), 0o600)
	case "resolve":
		artifacts := filepath.Join("planning", "artifacts")
		// Losing STATE.md is harmless, because Taskrail projects it again.
		return errors.Join(exec.Command("git", "rm", "--quiet", "--force", "planning/STATE.md").Run(),
			os.MkdirAll(artifacts, 0o700), os.WriteFile(filepath.Join(artifacts, "local.tsv"), []byte("local\n"), 0o600))
	case "unstaged":
		// The flag hides this edit from Git status and from a plain reset.
		hidden := filepath.Join("planning", "tasks", "T-003-ready.md")
		data, err := os.ReadFile(hidden)
		return errors.Join(err, os.WriteFile(hidden, append(data, "\nNot staged.\n"...), 0o600),
			exec.Command("git", "update-index", "--skip-worktree", hidden).Run(),
			os.WriteFile(filepath.Join("specs", "unstaged.md"), []byte("not staged\n"), 0o600))
	}
	return nil
}

func runParallelLoopChild(conflictMode string) int {
	prompt, err := io.ReadAll(os.Stdin)
	if err != nil {
		return 98
	}
	first := strings.SplitN(string(prompt), "\n", 2)[0]
	if strings.HasPrefix(first, "Use this coordinator-owned parallel integration prompt") {
		if strings.Contains(first, "aggregate_gate") && os.Getenv("REVIEW_EVENT_RECORD") != "" {
			head, _ := exec.Command("git", "rev-parse", "HEAD").Output()
			f, err := os.OpenFile(os.Getenv("REVIEW_EVENT_RECORD"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
			if err != nil {
				return 95
			}
			fmt.Fprintf(f, "aggregate %s", head)
			f.Close()
		}
		if conflictMode == "" || conflictMode == "unmerged" || strings.Contains(first, "aggregate_gate") {
			return 0
		}
		// The prompt leads to the reports in the worker's clone (T-586).
		_, evidence, _ := strings.Cut(string(prompt), "../worker-02/")
		evidence, _, _ = strings.Cut(evidence, "\n")
		if reports, _ := filepath.Glob(filepath.Join("..", "worker-02", evidence, "*", "report.json")); len(reports) != 1 {
			_, _ = fmt.Fprintf(os.Stderr, "no worker report at %q\n", evidence)
			return 95
		}
		commands := [][]string{{"git", "checkout", "--theirs", "--", "shared.txt"}, {"git", "add", "shared.txt"}}
		switch conflictMode {
		case "commit":
			commands = append(commands, []string{"git", "-c", "user.name=Resolver", "-c", "user.email=resolver@example.com", "commit", "-m", "child resolution"})
		case "move-head":
			commands = append(commands, []string{"git", "reset", "--hard", "HEAD^"})
		}
		for _, args := range commands {
			if output, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
				_, _ = fmt.Fprintf(os.Stderr, "%v: %v\n%s", args, err, output)
				return 95
			}
		}
		if err := writeParallelConflictLeftovers(conflictMode); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err)
			return 95
		}
		return 0
	}
	if strings.HasPrefix(first, "Run the repository's full aggregate validation") {
		return 0
	}
	if strings.HasPrefix(first, "Refresh this one open review change") {
		return 0
	}
	fields := strings.Fields(first)
	if len(fields) < 5 || strings.Join(fields[:4], " ") != "Implement the selected task" {
		return 97
	}
	taskID := strings.TrimSuffix(fields[4], ".")
	if taskID == os.Getenv("LOOP_CHILD_STOP_TASK") {
		_ = os.WriteFile(os.Getenv("LOOP_CHILD_STOP_RECORD"), []byte(taskID), 0o600)
		return 7
	}
	if conflictMode == "semantic" {
		product, data := "independent.txt", taskID+"\n"
		if taskID == "T-001-ready" {
			product, data = "api.go", "package fixture\nfunc New() {}\n"
		}
		if taskID == "T-002-ready" {
			product, data = "caller.go", "package fixture\nfunc Caller() { Old() }\n"
		}
		if err := os.WriteFile(product, []byte(data), 0o600); err != nil {
			return 94
		}
		if err := exec.Command("git", "add", product).Run(); err != nil {
			return 94
		}
	} else if conflictMode != "" {
		product := "shared.txt"
		if taskID == "T-003-ready" {
			product = "independent.txt"
		}
		if err := os.WriteFile(product, []byte(taskID+"\n"), 0o600); err != nil {
			return 94
		}
		if err := exec.Command("git", "add", product).Run(); err != nil {
			return 94
		}
	}
	if os.Getenv("LOOP_CHILD_MANUAL_TEST") != "" {
		dir := filepath.Join("planning", "artifacts", "manual-test", taskID, "20270101T000000Z")
		if errors.Join(os.MkdirAll(dir, 0o700), os.WriteFile(filepath.Join(dir, "report.md"), []byte("pass\n"), 0o600)) != nil {
			return 94
		}
	}
	if hidden := os.Getenv("LOOP_CHILD_HIDE_EDIT"); hidden != "" {
		if errors.Join(os.WriteFile(hidden, []byte("hidden\n"), 0o600), exec.Command("git", "update-index", "--skip-worktree", hidden).Run()) != nil {
			return 94
		}
	}
	if hidden := os.Getenv("LOOP_CHILD_HIDE_FILE"); hidden != "" {
		if os.WriteFile(hidden, nil, 0o600) != nil {
			return 94
		}
	}
	commands := [][]string{
		{os.Getenv("TASKRAIL"), "start", taskID},
		{os.Getenv("TASKRAIL"), "complete", taskID, "--note", "parallel test"},
		{os.Getenv("TASKRAIL"), "verify", taskID, "--result", "pass", "--summary", "parallel test", "--details", "parallel test"},
		{"git", "add", "planning"},
		{"git", "commit", "-m", "complete " + taskID},
	}
	for _, args := range commands {
		if kept := os.Getenv("LOOP_CHILD_KEEP_ONLY_REPORT"); kept != "" && taskID == "T-001-ready" && args[0] == "git" && args[1] == "add" {
			dirs, _ := filepath.Glob(filepath.Join("planning", "artifacts", "verify", taskID, "*"))
			for _, dir := range dirs {
				if !strings.HasSuffix(dir, kept) && os.RemoveAll(dir) != nil {
					return 94
				}
			}
		}
		command := exec.Command(args[0], args[1:]...)
		if args[0] == "git" && args[1] == "commit" {
			command.Env = append(os.Environ(),
				"GIT_AUTHOR_NAME=Parallel Worker", "GIT_AUTHOR_EMAIL=parallel-worker@example.com", "GIT_AUTHOR_DATE=2001-02-03T04:05:06Z",
				"GIT_COMMITTER_NAME=Parallel Worker", "GIT_COMMITTER_EMAIL=parallel-worker@example.com", "GIT_COMMITTER_DATE=2001-02-03T04:05:06Z")
		}
		if output, err := command.CombinedOutput(); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "%v: %v\n%s", args, err, output)
			return 96
		}
	}
	return loopCheckChildOutcome()
}
