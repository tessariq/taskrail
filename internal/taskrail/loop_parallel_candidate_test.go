package taskrail

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// T-427: each candidate is valid against the base, so only validating the
// replayed combination can reject the second one.
func TestParallelIntegrationRejectsInvalidReplayedCandidate(t *testing.T) {
	for name, tc := range map[string]struct {
		edit   func(t *testing.T, root string)
		reason string
	}{
		"state already current": {func(t *testing.T, root string) {
			writeTask(t, root, "T-002-ready", "T-002-ready", "todo", "high", "specs/v0.1.0.md#extra", nil)
		}, "T-002-ready invalid spec_ref"},
		// The new task forces a reprojection, which reports invalid verification
		// evidence but does not fail.
		"state reprojected": {func(t *testing.T, root string) {
			writeTask(t, root, "T-004-followup", "Followup", "todo", "high", "specs/v0.1.0.md#summary", nil)
			candidate := newTestService(t, root, time.Now())
			state, err := candidate.loadState()
			if err != nil {
				t.Fatal(err)
			}
			id := strings.Repeat("a", 32)
			state.Frontmatter.LastVerificationID = id
			state.Frontmatter.LastVerificationResult = "pass for T-002-ready at 2026-01-02T03:04:05Z id " + id
			data, err := candidate.marshalState(state)
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, candidate.paths.StateFile, string(data))
		}, "state verification tuple must match"},
	} {
		t.Run(name, func(t *testing.T) {
			clearLoopChildEnvironment(t)
			t.Setenv("GO_WANT_LOOP_CHILD", "1")
			repo, svc := loopFixture(t)
			spec := filepath.Join("specs", "v0.1.0.md")
			original := readFileString(t, filepath.Join(repo, spec))
			writeFile(t, filepath.Join(repo, spec), original+"\n## Extra\n\nShared contract.\n")
			for _, id := range []string{"T-001-ready", "T-002-ready", "T-003-ready"} {
				writeTask(t, repo, id, id, "todo", "high", "specs/v0.1.0.md#summary", nil)
			}
			if _, err := svc.Repair(RepairInput{Apply: true}); err != nil {
				t.Fatal(err)
			}
			runGit(t, repo, "add", ".")
			runGit(t, repo, "commit", "-m", "prepare batch")
			batch := ParallelBatch{Workers: []ParallelWorker{
				parallelCandidateFixture(t, repo, "T-001-ready", func(root string) { writeFile(t, filepath.Join(root, spec), original) }),
				parallelCandidateFixture(t, repo, "T-002-ready", func(root string) { tc.edit(t, root) }),
				parallelCandidateFixture(t, repo, "T-003-ready", func(root string) { writeFile(t, filepath.Join(root, "independent.txt"), "independent\n") }),
			}}
			invocation := LoopInvocation{MaxIterations: 1, Child: []string{os.Args[0], "-test.run=^TestLoopLaunchChildHelper$", "--", "observe", filepath.Join(t.TempDir(), "record")}}
			snapshot, err := svc.LoopPreflight(invocation)
			if err != nil {
				t.Fatal(err)
			}
			plan := ParallelPlan{BaseRef: snapshot.Git().Ref, BaseHead: snapshot.Git().Head}
			root := filepath.Join(t.TempDir(), "integration")
			violations := svc.integrateParallelWorkers(context.Background(), invocation, snapshot, plan, root, &batch, nil, nil)

			rejected := batch.Workers[1]
			if rejected.Outcome != "integration_failed" || rejected.Integrated || rejected.IntegratedCommit != nil ||
				len(rejected.Violations) != 1 || rejected.Violations[0].Code != "integration_failed" || !strings.Contains(rejected.Violations[0].Message, tc.reason) {
				t.Fatalf("invalid candidate = %+v, want integration_failed with %q", rejected, tc.reason)
			}
			if !slices.Equal(batch.Integration.AcceptedTasks, []string{"T-001-ready", "T-003-ready"}) || !batch.Integration.AggregatePass || len(violations) != 0 {
				t.Fatalf("integration = %+v, violations = %+v", batch.Integration, violations)
			}
			parent, err := gitCommand(root, "rev-parse", *batch.Workers[2].IntegratedCommit+"^")
			if err != nil || strings.TrimSpace(parent) != *batch.Workers[0].IntegratedCommit {
				t.Fatalf("later candidate parent = %q, %v; want the head before the rejected candidate", parent, err)
			}
		})
	}
}

// A child that redirects the clone's worktree must not aim rollback at files
// outside the clone.
func TestParallelIntegrationRollbackStaysInsideClone(t *testing.T) {
	outside := t.TempDir()
	victim := filepath.Join(outside, "victim.txt")
	writeFile(t, victim, "keep\n")
	batch, violations := integrateConflictWithChild(t, LoopInvocation{MaxIterations: 1, Child: []string{"git", "config", "core.worktree", outside}})
	if !hasLoopIntegrityCode(violations, "git_config_changed") {
		t.Fatalf("integration = %+v, violations = %+v, want configuration rejection", batch.Integration, violations)
	}
	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 1 || readFileString(t, victim) != "keep\n" {
		t.Fatalf("rollback changed files outside the clone: %v, %v", entries, err)
	}
}

func TestParallelRollbackRefusesReplacedClone(t *testing.T) {
	outside, _ := loopFixture(t)
	head, err := gitCommand(outside, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(outside, "victim.txt")
	writeFile(t, victim, "keep\n")
	link := filepath.Join(t.TempDir(), "integration")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("replace clone with a symlink: %v", err)
	}
	err = loopParallelRollbackIntegration(context.Background(), link, strings.TrimSpace(head), &ParallelWorker{}, nil, errors.New("candidate failed"))
	if !errors.Is(err, errParallelRollback) || !fileExists(victim) {
		t.Fatalf("rollback through a replaced clone = %v, victim kept = %t", err, fileExists(victim))
	}
}

// A lock directory left in the clone makes every reset fail.
func TestParallelIntegrationStopsAfterUnverifiedRollback(t *testing.T) {
	batch, violations := integrateConflictWithChild(t, LoopInvocation{MaxIterations: 1, Child: []string{"git", "init", "--bare", ".git/index.lock"}})
	if batch.Workers[1].Outcome != "integration_failed" || len(violations) != 1 || violations[0].Code != "integration_failed" {
		t.Fatalf("worker = %+v, violations = %+v, want a coded stop", batch.Workers[1], violations)
	}
}

// The reason a batch stops must match what happened, and each of these stops it.
func TestParallelFailureStopsWithItsOwnReason(t *testing.T) {
	missing := &ParallelCheck{Evidence: LoopCheckEvidence{MutationViolations: []MachineViolation{{Code: "check_evidence_missing", Message: "snapshots unavailable"}}}}
	mutated := &ParallelCheck{Evidence: LoopCheckEvidence{MutationViolations: []MachineViolation{{Code: "check_mutation", Message: "changed"}}}}
	survivor := fmt.Errorf("%w: has survivors", errParallelProcessMayRemain)
	for name, tc := range map[string]struct {
		check         *ParallelCheck
		err           error
		codes, reason string
	}{
		"remaining process with leftovers": {&ParallelCheck{}, errors.Join(errParallelRollback, survivor), "integration_failed", "has survivors"},
		"remaining process with mutation":  {mutated, survivor, "integration_failed,check_mutation", "has survivors"},
		"remaining process changed config": {nil, errors.Join(errLoopGitConfigChanged, survivor), "git_config_changed,integration_failed", "has survivors"},
		"check without snapshots":          {missing, errors.New("check failed"), "integration_failed", "snapshots unavailable"},
		"clone cannot be rebuilt":          {nil, fmt.Errorf("%w: disk full", errParallelRebuild), "integration_failed", "disk full"},
		"configuration change":             {nil, errLoopGitConfigChanged, "git_config_changed", ""},
	} {
		t.Run(name, func(t *testing.T) {
			violations, stop := recordParallelIntegrationFailure(&ParallelWorker{Check: tc.check}, tc.err)
			codes, messages := []string{}, ""
			for _, violation := range violations {
				codes, messages = append(codes, violation.Code), messages+violation.Message
			}
			if !stop || strings.Join(codes, ",") != tc.codes || !strings.Contains(messages, tc.reason) {
				t.Fatalf("violations = %+v, stop = %t", violations, stop)
			}
		})
	}
}

// Git clean and status report neither of these leftovers.
func TestParallelRollbackRemovesHiddenLeftovers(t *testing.T) {
	root, _ := loopFixture(t)
	submodule, err := gitCommand(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "update-index", "--add", "--cacheinfo", "160000,"+strings.TrimSpace(submodule)+",vendor")
	runGit(t, root, "commit", "-m", "add submodule")
	head, err := gitCommand(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	leftover, spec := filepath.Join(root, "vendor", "leftover.txt"), filepath.Join(root, "specs", "v0.1.0.md")
	writeFile(t, leftover, "rejected\n")
	runGit(t, root, "update-index", "--skip-worktree", "specs/v0.1.0.md")
	writeFile(t, spec, "rejected\n")
	failure := errors.New("candidate failed")
	if err := loopParallelRollbackIntegration(context.Background(), root, strings.TrimSpace(head), &ParallelWorker{}, nil, failure); err != failure {
		t.Fatalf("rollback = %v, want the verified candidate failure", err)
	}
	if fileExists(leftover) || readFileString(t, spec) == "rejected\n" {
		t.Fatal("rejected bytes survived a verified rollback")
	}
}

// Deleting untracked files could race a process that still writes, and would
// destroy the evidence of what it did.
func TestParallelRollbackKeepsRemainingProcessEvidence(t *testing.T) {
	root, _ := loopFixture(t)
	head, err := gitCommand(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	evidence, spec := filepath.Join(root, "evidence.txt"), filepath.Join(root, "specs", "v0.1.0.md")
	writeFile(t, evidence, "written\n")
	writeFile(t, spec, "rejected\n")
	err = loopParallelRollbackIntegration(context.Background(), root, strings.TrimSpace(head), &ParallelWorker{}, nil, errParallelProcessMayRemain)
	if !errors.Is(err, errParallelProcessMayRemain) || !fileExists(evidence) || readFileString(t, spec) == "rejected\n" {
		t.Fatalf("rollback = %v, evidence kept = %t, want tracked files reset only", err, fileExists(evidence))
	}
}

// The nested repository satisfies the validator, but its files are not committed.
func TestParallelCandidateValidatesCommittedTree(t *testing.T) {
	root, _ := loopFixture(t)
	nested := filepath.Join(root, "specs", "nested")
	runGit(t, root, "init", nested)
	writeFile(t, filepath.Join(nested, "extra.md"), "# Extra\n\n## Detail\n")
	runGit(t, nested, "add", ".")
	runGit(t, nested, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "nested")
	writeTask(t, root, "T-001-ready", "Ready", "todo", "high", "specs/nested/extra.md#detail", nil)
	runGit(t, root, "add", ".")
	if _, err := prepareParallelCandidateCommit(root); err == nil || !strings.Contains(err.Error(), "candidate tree to commit: repository validation failed") {
		t.Fatalf("candidate preparation = %v, want the committed tree rejected", err)
	}
}

// The aggregate pre-check reads the worktree, so a leftover that only it would
// reject must fail this candidate instead of the whole batch.
func TestParallelCandidateRejectsInvalidLeftoverReport(t *testing.T) {
	root, _ := loopFixture(t)
	writeTask(t, root, "T-001-ready", "Ready", "todo", "high", "specs/v0.1.0.md#summary", nil)
	service := newTestService(t, root, time.Now())
	if _, err := service.Start("T-001-ready"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Complete("T-001-ready", "done"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Verify(VerifyInput{TaskID: "T-001-ready", Result: "pass", Summary: "ok", Details: "ok"}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(service.paths.VerifyDir); err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "add", ".")
	if _, err := prepareParallelCandidateCommit(root); err != nil {
		t.Fatalf("candidate without local reports: %v", err)
	}
	writeFile(t, filepath.Join(service.paths.VerifyDir, "T-001-ready", "incomplete", "report.json"), "{")
	if _, err := prepareParallelCandidateCommit(root); err == nil || !strings.Contains(err.Error(), "repository validation failed") {
		t.Fatalf("candidate preparation = %v, want the leftover report rejected", err)
	}
}

// An uncommitted attributes file must not change the bytes being validated. A personal
// ignore rule must not reject the marker, which is untracked in the export (T-558).
func TestParallelCandidateIgnoresLocalGitFiles(t *testing.T) {
	root, _ := loopFixture(t)
	ignore := filepath.Join(t.TempDir(), "ignore")
	writeFile(t, ignore, ".taskrail/\n")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.excludesFile")
	t.Setenv("GIT_CONFIG_VALUE_0", ignore)
	writeTask(t, root, "T-001-ready", "Ready", "todo", "high", "specs/v0.1.0.md#summary", nil)
	runGit(t, root, "add", "planning")
	writeFile(t, filepath.Join(root, ".gitattributes"), "planning/tasks/*.md working-tree-encoding=UTF-16\n")
	if err := validateParallelCandidateTree(newTestService(t, root, time.Now())); err != nil {
		t.Fatalf("valid candidate tree rejected: %v", err)
	}
}

// Windows Git refuses file paths of 260 characters or more and directories of
// 248 or more, so an export deeper than the clone would reject a candidate that
// the clone itself holds (T-427).
func TestParallelCandidateExportFitsWhereCloneFits(t *testing.T) {
	repo, _ := loopFixture(t)
	root := filepath.Join(t.TempDir(), "integration")
	runGit(t, repo, "clone", "--no-local", repo, root)
	const clonePathLength = 255
	specs := filepath.Join(root, "specs") + string(filepath.Separator)
	name := strings.Repeat("n", clonePathLength-len(specs)-len(".md")) + ".md"
	writeFile(t, specs+name, "# Long\n\n## Detail\n")
	writeTask(t, root, "T-001-ready", "Ready", "todo", "high", "specs/"+name+"#detail", nil)
	runGit(t, root, "add", ".")
	if _, err := prepareParallelCandidateCommit(root); err != nil {
		t.Fatalf("candidate that fits in the clone was rejected: %v", err)
	}
}

func TestParallelIntegrationCodesCloneFailure(t *testing.T) {
	_, svc := loopFixture(t)
	batch := ParallelBatch{}
	violations := svc.integrateParallelWorkers(context.Background(), LoopInvocation{}, LoopPreflightSnapshot{},
		ParallelPlan{BaseRef: "refs/heads/missing", BaseHead: "missing"}, filepath.Join(t.TempDir(), "integration"), &batch, nil, nil)
	if batch.Integration.AggregatePass || !hasLoopIntegrityCode(violations, "integration_failed") {
		t.Fatalf("integration = %+v, violations = %+v", batch.Integration, violations)
	}
}

func TestParallelAggregateCodesPreCheckFailures(t *testing.T) {
	for name, damage := range map[string]func(root string) error{
		"repository": func(root string) error {
			return os.WriteFile(filepath.Join(root, ".taskrail", "config.yml"), []byte("["), 0o600)
		},
		"snapshot":   func(root string) error { return os.Remove(filepath.Join(root, ".git", "index")) },
		"validation": func(root string) error { return os.Remove(filepath.Join(root, "specs", "README.md")) },
	} {
		t.Run(name, func(t *testing.T) {
			root, svc := loopFixture(t)
			if err := damage(root); err != nil {
				t.Fatal(err)
			}
			batch := ParallelBatch{}
			passed, violations := svc.runParallelAggregateChild(context.Background(), LoopInvocation{}, LoopPreflightSnapshot{}, &parallelIntegrationClone{root: root}, &batch, nil, nil)
			if passed || len(batch.Integration.Children) != 0 || !hasLoopIntegrityCode(violations, "integration_failed") {
				t.Fatalf("aggregate = passed:%t children:%+v violations:%+v", passed, batch.Integration.Children, violations)
			}
		})
	}
}

// parallelCloneOf treats a fixture as the integration clone at its current head.
func parallelCloneOf(t *testing.T, repo string) *parallelIntegrationClone {
	t.Helper()
	pristine := filepath.Join(t.TempDir(), "base")
	runGit(t, repo, "clone", "--no-local", "--no-checkout", repo, pristine)
	return &parallelIntegrationClone{root: repo, pristine: pristine, head: gitOutput(t, repo, "rev-parse", "HEAD")}
}

// parallelCandidateFixture commits one edit on a clone of repo, as a worker does.
func parallelCandidateFixture(t *testing.T, repo, taskID string, edit func(root string)) ParallelWorker {
	t.Helper()
	root := filepath.Join(t.TempDir(), taskID)
	runGit(t, repo, "clone", "--no-local", repo, root)
	runGit(t, root, "config", "user.email", "test@example.com")
	runGit(t, root, "config", "user.name", "Test")
	edit(root)
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-m", "candidate "+taskID)
	head, err := gitCommand(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	head = strings.TrimSpace(head)
	return ParallelWorker{Task: TaskLoopRow{TaskID: taskID}, Outcome: "completed_pass", CandidateHead: &head, CandidateCommit: &head, Workspace: &root}
}
