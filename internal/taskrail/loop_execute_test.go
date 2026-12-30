package taskrail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLoopExecuteDeliversTwoFreshVerifications(t *testing.T) {
	clearLoopChildEnvironment(t)
	t.Setenv("GO_WANT_LOOP_CHILD", "1")
	binary := buildTaskrailExecutable(t)
	previous := loopExecutablePath
	loopExecutablePath = func() (string, error) { return binary, nil }
	t.Cleanup(func() { loopExecutablePath = previous })
	check := buildLoopCheck(t)
	for _, checked := range []bool{false, true} {
		t.Run(fmt.Sprint(checked), func(t *testing.T) {
			repo, svc := loopFixture(t)
			writeFile(t, filepath.Join(repo, ".gitattributes"), "* text eol=lf\n")
			ids := []string{"T-001-ready", "T-002-ready"}
			for _, id := range ids {
				writeTask(t, repo, id, "Sequential delivery", "todo", "high", "specs/v0.1.0.md#summary", nil)
				if _, err := svc.MutateTaskLoopPolicy(LoopPolicyMutationInput{TaskID: id, Operation: LoopPolicyAllow, Reason: "sequential delivery"}); err != nil {
					t.Fatal(err)
				}
			}
			runGit(t, repo, "add", ".")
			runGit(t, repo, "commit", "-m", "allow sequential tasks")
			base := gitOutput(t, repo, "rev-parse", "HEAD")
			// The user's own flag and local edit stop neither task (T-609).
			writeFile(t, filepath.Join(repo, "README.md"), "my local edit\n")
			runGit(t, repo, "update-index", "--skip-worktree", "README.md")
			record := filepath.Join(t.TempDir(), "check-heads")
			t.Setenv("LOOP_CHECK_RECORD", record)
			t.Setenv("LOOP_CHECK_MODE", "pass")
			input := LoopInvocation{MaxIterations: 2, Child: []string{os.Args[0], "-test.run=^TestLoopLaunchChildHelper$", "--", "parallel-worker", "unused"}}
			if checked {
				input.Check = check
				template := "Implement the selected task {{TASK_ID}}.\n"
				writeFile(t, filepath.Join(repo, ".taskrail", "prompts", "v1", "task-implementation.md"), template)
				runGit(t, repo, "add", ".")
				runGit(t, repo, "commit", "--amend", "--no-edit")
				base = gitOutput(t, repo, "rev-parse", "HEAD")
				input.AllowPromptOverrideSHA256 = promptDigest([]byte(template))
			}
			report, err := svc.LoopExecute(context.Background(), input)
			if err != nil || report.Outcome != "no_work" || report.IterationsCompleted != 2 {
				t.Fatalf("two-task delivery: %+v, %v", report, err)
			}
			commits := strings.Fields(gitOutput(t, repo, "rev-list", "--reverse", base+"..HEAD"))
			if len(commits) != 2 || gitOutput(t, repo, "status", "--porcelain") != "" {
				t.Fatalf("delivery commits/cleanliness: %v", commits)
			}
			seen := map[string]bool{}
			for i, id := range ids {
				task, state, reports, _ := svc.loopPostflightLifecycle(id)
				meta := task.Frontmatter.CompletionVerificationMetadata
				if task.Frontmatter.Status != "completed" || meta.LastVerificationResult != "pass" || meta.CompletionID == "" || meta.LastVerifiedCompletionID != meta.CompletionID || meta.LastVerificationPreviousID != "" {
					t.Fatalf("task %s completion metadata: %+v", id, meta)
				}
				if !lowerHex32.MatchString(meta.LastVerificationID) || seen[meta.LastVerificationID] {
					t.Fatalf("task %s verification identity is invalid or reused: %q", id, meta.LastVerificationID)
				}
				artifact, ok := reports[meta.LastVerificationID]
				if !ok || artifact.TaskID != id || artifact.Result != "pass" || valueOrEmpty(artifact.ObservedCompletionID) != meta.CompletionID || artifact.PreviousVerificationID != nil {
					t.Fatalf("task %s metadata/artifact: %+v %+v", id, meta, artifact)
				}
				seen[meta.LastVerificationID] = true
				committed := gitOutput(t, repo, "show", commits[i]+":planning/tasks/"+id+".md")
				if !strings.Contains(committed, meta.LastVerificationID) || !strings.Contains(committed, meta.CompletionID) {
					t.Fatalf("delivery commit lacks task bindings: %s", committed)
				}
				if i == 1 && (valueOrEmpty(report.LastIteration.VerificationIDAfter) != meta.LastVerificationID || valueOrEmpty(report.LastIteration.ObservedCompletionID) != meta.CompletionID || state.Frontmatter.LastVerificationID != meta.LastVerificationID) {
					t.Fatalf("final observations disagree: %+v", report.LastIteration)
				}
			}
			if checked && strings.Join(strings.Fields(readBytes(t, record)), "\n") != strings.Join(commits, "\n") {
				t.Fatalf("checks did not observe both deliveries in order: %s", readBytes(t, record))
			}
		})
	}
}

// reworkTask leaves a todo task whose latest verification failed, and returns
// the ID of that verification.
func reworkTask(t *testing.T, svc *Service, taskID string) string {
	t.Helper()
	if _, err := svc.Block(taskID, "stuck"); err != nil {
		t.Fatal(err)
	}
	failed, err := svc.Verify(VerifyInput{TaskID: taskID, Result: "fail", Summary: "stuck"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Unblock(taskID, "ready"); err != nil {
		t.Fatal(err)
	}
	return failed.VerificationID
}

// Validation accepts a missing report, so the workspace that claims a fresh pass
// must itself insist on the report (T-491). The same child hides an edit and a new
// file from Git status, which must be reasons of their own (T-609, T-615).
func TestLoopExecuteRefusesPassWithoutItsFreshReport(t *testing.T) {
	clearLoopChildEnvironment(t)
	t.Setenv("GO_WANT_LOOP_CHILD", "1")
	binary := buildTaskrailExecutable(t)
	config := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(config, "missing"))
	t.Setenv("XDG_CONFIG_HOME", config)
	previous := loopExecutablePath
	t.Cleanup(func() { loopExecutablePath = previous })
	check := passingLoopCheck(t)
	t.Setenv("LOOP_CHILD_HIDE_EDIT", "README.md")
	t.Setenv("LOOP_CHILD_HIDE_FILE", "helper.txt")
	namesHidden := func(violations []MachineViolation) bool {
		names := func(file string) bool {
			return slices.ContainsFunc(violations, func(violation MachineViolation) bool {
				return violation.Code == "delivery_dirty" && strings.HasSuffix(violation.Message, fmt.Sprintf(": %q", file))
			})
		}
		return names("README.md") && names("helper.txt")
	}
	for _, width := range []int{1, 2} {
		t.Run(fmt.Sprintf("parallel %d", width), func(t *testing.T) {
			// The rule for the hidden file appears after the loop has started and before a worker
			// has its clone. The child of another worker can be that early.
			writeFile(t, filepath.Join(config, "git", "ignore"), "")
			var once sync.Once
			loopExecutablePath = func() (string, error) {
				once.Do(func() { writeFile(t, filepath.Join(config, "git", "ignore"), "helper.txt\n") })
				return binary, nil
			}
			repo, svc := loopFixture(t)
			for _, id := range []string{"T-001-ready", "T-002-ready"} {
				writeTask(t, repo, id, "Ready", "todo", "high", "specs/v0.1.0.md#summary", nil)
				setLoopPolicy(t, repo, id, "allow", "independent work")
			}
			if width == 2 { // clones do not have this setting
				runGit(t, repo, "config", "core.excludesFile", filepath.Join(config, "of-the-source"))
			}
			t.Setenv("LOOP_CHILD_KEEP_ONLY_REPORT", reworkTask(t, svc, "T-001-ready"))
			runGit(t, repo, "add", ".")
			runGit(t, repo, "commit", "-m", "allow tasks")
			head := gitOutput(t, repo, "rev-parse", "HEAD")
			child := []string{os.Args[0], "-test.run=^TestLoopLaunchChildHelper$", "--", "parallel-worker", "unused"}

			report, err := svc.LoopExecute(context.Background(), LoopInvocation{MaxIterations: width, Parallel: width, Check: check, Child: child})
			if err != nil {
				t.Fatal(err)
			}
			if width == 1 {
				if report.Outcome != "invalid_postflight" || report.LastIteration.LifecycleCandidate != nil || report.LastIteration.Check != nil ||
					!hasLoopIntegrityCode(report.MutationViolations, "verification_report_missing") || !namesHidden(report.MutationViolations) {
					t.Fatalf("report = %+v, iteration = %+v", report, report.LastIteration)
				}
				return
			}
			if report.Outcome != "batch_failed" || gitOutput(t, repo, "rev-parse", "HEAD") != head {
				t.Fatalf("report = %+v", report)
			}
			for _, worker := range report.Parallel.Workers {
				// For the second worker, the hidden files are the only reason.
				if worker.Outcome != "invalid_postflight" || worker.CandidateCommit != nil || worker.Integrated ||
					hasLoopIntegrityCode(worker.Violations, "verification_report_missing") != (worker.Task.TaskID == "T-001-ready") || !namesHidden(worker.Violations) {
					t.Fatalf("worker = %+v", worker)
				}
			}
		})
	}
}

func TestLoopExecuteReportsInitialNoWorkWithoutLaunchingChild(t *testing.T) {
	clearLoopChildEnvironment(t)
	_, svc := loopFixture(t)

	report, err := svc.LoopExecute(context.Background(), LoopInvocation{MaxIterations: 1, Child: []string{"not-run"}})
	if err != nil {
		t.Fatalf("LoopExecute: %v", err)
	}
	if report.Outcome != "no_work" || report.LastIteration != nil || report.IterationsCompleted != 0 || report.RemainingTask != nil {
		t.Fatalf("report = %+v, want initial no-work diagnostic", report)
	}
	if report.Remote != "not_checked" || report.NextAction == "" || report.Executable.Path == "" {
		t.Fatalf("unsafe or incomplete diagnostic = %+v", report)
	}
}

func TestLoopExecuteRefusesUnauthorizedReplacementPrompt(t *testing.T) {
	clearLoopChildEnvironment(t)
	repo, svc := loopFixture(t)
	promptPath := filepath.Join(repo, ".taskrail", "prompts", "v1", "task-implementation.md")
	if err := os.MkdirAll(filepath.Dir(promptPath), 0o755); err != nil {
		t.Fatalf("create prompt directory: %v", err)
	}
	template, err := builtinPrompts.ReadFile("prompts/v1/task-implementation.md")
	if err != nil {
		t.Fatalf("read builtin prompt: %v", err)
	}
	if err := os.WriteFile(promptPath, append(template, []byte("\nReplacement authorization test.\n")...), 0o644); err != nil {
		t.Fatalf("write replacement prompt: %v", err)
	}
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "replacement prompt")

	_, err = svc.LoopExecute(context.Background(), LoopInvocation{MaxIterations: 1, Child: []string{"not-run"}})
	if MachineFailureFor(err).Code != MachineCodePromptInvalid {
		t.Fatalf("LoopExecute error = %v, want prompt_invalid", err)
	}
}

// T-432: an authorized template that cannot be rendered has no rendered digest
// to report, so execution refuses it before any child, as dry-run does.
func TestLoopExecuteRefusesUnrenderablePrompt(t *testing.T) {
	clearLoopChildEnvironment(t)
	repo, svc := loopFixture(t)
	writeTask(t, repo, "T-001-ready", "Ready", "todo", "high", "specs/v0.1.0.md#summary", nil)
	setLoopPolicy(t, repo, "T-001-ready", "allow", "independent work")
	template := "Implement {{UNKNOWN}}.\n"
	writeFile(t, filepath.Join(repo, ".taskrail", "prompts", "v1", "task-implementation.md"), template)
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "unrenderable prompt")

	report, err := svc.LoopExecute(context.Background(), LoopInvocation{MaxIterations: 1, Child: []string{"not-run"}, AllowPromptOverrideSHA256: promptDigest([]byte(template))})
	if MachineFailureFor(err).Code != MachineCodePromptInvalid || report.LastIteration != nil {
		t.Fatalf("LoopExecute = %+v, %v; want prompt_invalid without an iteration", report, err)
	}
}

// T-471: an iteration rereads its prompt inputs, so the prompt frozen at the start
// has to hold for them, whichever way they changed. The authorization check also
// refuses some of these changes, but not one back to the built-in prompt.
func TestLoopExecuteAdvanceRefusesChangedPrompt(t *testing.T) {
	builtin, err := builtinPrompts.ReadFile("prompts/v1/task-implementation.md")
	if err != nil {
		t.Fatal(err)
	}
	const other = "Implement {{TASK_ID}}.\n"
	for _, test := range []struct{ name, before, after string }{
		{"built-in to replacement", "", other},
		{"replacement to built-in with the same bytes", string(builtin), ""},
		{"replacement to replacement", string(builtin), other},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo, svc := loopFixture(t)
			writeTask(t, repo, "T-001-ready", "Ready", "todo", "high", "specs/v0.1.0.md#summary", nil)
			setLoopPolicy(t, repo, "T-001-ready", "allow", "independent work")
			invocation := LoopInvocation{MaxIterations: 2, Child: []string{"not-run"}}
			prompt := filepath.Join(repo, ".taskrail", "prompts", "v1", "task-implementation.md")
			if test.before != "" {
				writeFile(t, prompt, test.before)
				invocation.AllowPromptOverrideSHA256 = promptDigest([]byte(test.before))
			}
			runGit(t, repo, "add", ".")
			runGit(t, repo, "commit", "-m", "allow task")
			snapshot, err := svc.LoopPreflight(invocation)
			if err != nil {
				t.Fatal(err)
			}
			if snapshot.prompt, err = svc.freezeLoopPrompt(snapshot); err != nil {
				t.Fatal(err)
			}
			if test.after != "" {
				writeFile(t, prompt, test.after)
			} else if err := os.Remove(prompt); err != nil {
				t.Fatal(err)
			}

			report := LoopDiagnostic{IterationsCompleted: 1}
			_, _, done := svc.loopExecuteAdvance(context.Background(), &report, invocation, snapshot)

			if !done || report.Outcome != "invalid_postflight" || !report.GitReread || !hasLoopIntegrityCode(report.MutationViolations, "prompt_changed") ||
				!strings.Contains(report.MutationViolations[0].Message, "the loop started with ") {
				t.Fatalf("advance = done:%t %+v, want a prompt refused for the frozen one", done, report)
			}
		})
	}
}

// T-470: the repository can change between a delivered task and the next selection.
func TestLoopExecuteAdvanceExplainsStop(t *testing.T) {
	remove := func(path ...string) func(*testing.T, string) {
		return func(t *testing.T, repo string) {
			if err := os.Remove(filepath.Join(append([]string{repo}, path...)...)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, test := range []struct {
		name     string
		damage   func(t *testing.T, repo string)
		valid    bool
		mutation string
	}{
		{"invalid task", func(t *testing.T, repo string) {
			writeTask(t, repo, "T-001-ready", "Ready", "finished", "high", "specs/v0.1.0.md#summary", nil)
		}, false, ""},
		{"missing state on another branch", func(t *testing.T, repo string) {
			runGit(t, repo, "checkout", "-q", "-b", "side")
			remove("planning", "STATE.md")(t, repo)
		}, false, ""},
		{"unreadable Git index", remove(".git", "index"), true, "postflight_evidence_missing"},
		{"missing state and unreadable Git index", func(t *testing.T, repo string) {
			remove("planning", "STATE.md")(t, repo)
			remove(".git", "index")(t, repo)
		}, false, "postflight_evidence_missing"},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo, svc := loopFixture(t)
			writeTask(t, repo, "T-001-ready", "Ready", "todo", "high", "specs/v0.1.0.md#summary", nil)
			setLoopPolicy(t, repo, "T-001-ready", "allow", "independent work")
			runGit(t, repo, "add", ".")
			runGit(t, repo, "commit", "-m", "allow task")
			invocation := LoopInvocation{MaxIterations: 2, Child: []string{"not-run"}}
			snapshot, err := svc.LoopPreflight(invocation)
			if err != nil {
				t.Fatal(err)
			}
			report := loopDiagnosticBase(snapshot, &loopOwnership{invocation: "id", executable: loopStagedExecutable{Path: "/staged", SHA256: strings.Repeat("0", 64)}})
			report.IterationsCompleted = 1
			runGit(t, repo, "commit", "--allow-empty", "-m", "delivered task")
			delivered := strings.TrimSpace(gitOutput(t, repo, "rev-parse", "HEAD"))
			report.Git.HeadAfter, report.Git.Commits = delivered, []string{delivered}
			test.damage(t, repo)

			_, _, done := svc.loopExecuteAdvance(context.Background(), &report, invocation, snapshot)

			requireLoopReportContract(t, report)
			codes := ""
			for _, violation := range report.MutationViolations {
				codes += violation.Code
			}
			if !done || report.Outcome != "invalid_postflight" || report.Validation.Valid != test.valid || codes != test.mutation ||
				report.Git.Clean || report.Git.Ref != snapshot.Git().Ref || report.Git.HeadAfter != delivered || strings.Join(report.Git.Commits, " ") != delivered ||
				report.GitReread != (test.mutation == "") || (report.RemainingTask != nil) != test.valid {
				t.Fatalf("advance = done:%t %+v", done, report)
			}
		})
	}
}

// T-470: an interrupt during the selection after the last task still ends the loop.
func TestLoopExecuteAdvanceStopsForInterrupt(t *testing.T) {
	for policy, uninterrupted := range map[string]string{"allow": "iteration_limit", "hold": "no_work"} {
		t.Run(uninterrupted, func(t *testing.T) {
			repo, svc := loopFixture(t)
			writeTask(t, repo, "T-001-ready", "Ready", "todo", "high", "specs/v0.1.0.md#summary", nil)
			setLoopPolicy(t, repo, "T-001-ready", policy, "independent work")
			runGit(t, repo, "add", ".")
			runGit(t, repo, "commit", "-m", "set policy")
			invocation := LoopInvocation{MaxIterations: 1, Child: []string{"not-run"}}
			snapshot, err := svc.LoopPreflight(invocation)
			if err != nil {
				t.Fatal(err)
			}
			advance := func(ctx context.Context) LoopDiagnostic {
				report := loopDiagnosticBase(snapshot, &loopOwnership{})
				report.IterationsCompleted, report.LastIteration = 1, &LoopIteration{TaskID: "T-000-done", Outcome: "completed_pass"}
				if _, _, done := svc.loopExecuteAdvance(ctx, &report, invocation, snapshot); !done {
					t.Fatalf("advance continued: %+v", report)
				}
				return report
			}
			ctx, cancel := context.WithCancelCause(context.Background())
			cancel(errors.New("test interrupt"))

			if report := advance(context.Background()); report.Outcome != uninterrupted {
				t.Errorf("without an interrupt = %+v, want %s", report, uninterrupted)
			}
			if report := advance(ctx); report.Outcome != "child_failed" || !loopViolationReported(report.ProcessViolations, "interrupted") ||
				(report.RemainingTask != nil) != (policy == "allow") {
				t.Errorf("interrupted = %+v, want child_failed with its reason", report)
			}
		})
	}
}

func TestLoopDiagnosticGitHasNoRemoteMember(t *testing.T) {
	report := loopDiagnosticBase(LoopPreflightSnapshot{git: LoopGitSnapshot{Ref: "refs/heads/main", Head: "before", Clean: true}, storage: LoopStorageSnapshot{Mode: "committed", Root: "."}, review: LoopReviewSnapshot{ConfiguredMaxRounds: 1, EffectiveMaxRounds: 1, MaxReviewersPerRound: 3, FinalDiffReviewRequiredOnChange: true, Source: "config"}}, &loopOwnership{invocation: "id", executable: loopStagedExecutable{Path: "/staged", SHA256: "digest"}})
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal diagnostic: %v", err)
	}
	var raw struct {
		Git map[string]json.RawMessage `json:"git"`
	}
	if err := json.Unmarshal(encoded, &raw); err != nil {
		t.Fatalf("decode diagnostic: %v", err)
	}
	if _, present := raw.Git["remote"]; present {
		t.Fatalf("terminal git includes remote: %s", encoded)
	}
}

func TestNextLoopIterationSnapshotAdvancesGitEvidence(t *testing.T) {
	clearLoopChildEnvironment(t)
	repo, svc := loopFixture(t)
	before, err := svc.LoopPreflight(LoopInvocation{MaxIterations: 2, Child: []string{"not-run"}})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	runGit(t, repo, "commit", "--allow-empty", "-m", "delivered first task")
	writeFile(t, filepath.Join(repo, ".git", "info", "exclude"), "helper.txt\n")
	runGit(t, repo, "config", "user.name", "Agent") // the first child's identity must not become the operator's
	after, err := svc.nextLoopIterationSnapshot(before)
	if err != nil {
		t.Fatalf("next iteration snapshot: %v", err)
	}
	if after.Git().Head == before.Git().Head || after.Git().Head == "" {
		t.Fatalf("Git evidence did not advance: before=%+v after=%+v", before.Git(), after.Git())
	}
	// The rule of the first child may hide a file of the second (T-615).
	if !reflect.DeepEqual(after.ignored, before.ignored) {
		t.Fatalf("ignore rules = %+v, want those of the start %+v", after.ignored, before.ignored)
	}
	if len(before.identities) != 2 || !slices.Equal(after.identities, before.identities) {
		t.Fatalf("Git identities changed: before=%v after=%v", before.identities, after.identities)
	}
}

func TestLoopExecuteStopsAfterFailedChild(t *testing.T) {
	clearLoopChildEnvironment(t)
	t.Setenv("GO_WANT_LOOP_CHILD", "1")
	repo, svc := loopFixture(t)
	writeTask(t, repo, "T-001-ready", "Ready", "todo", "high", "specs/v0.1.0.md#summary", nil)
	taskPath := repo + "/planning/tasks/T-001-ready.md"
	task := string(readBytes(t, taskPath))
	writeFile(t, taskPath, strings.Replace(task, "updated_at:", "loop_policy: allow\nloop_reason: test execution\nupdated_at:", 1))
	if _, err := svc.Repair(RepairInput{Apply: true}); err != nil {
		t.Fatalf("repair loop fixture: %v", err)
	}
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "allow task")

	record := filepath.Join(t.TempDir(), "failed-child")
	report, err := svc.LoopExecute(context.Background(), LoopInvocation{MaxIterations: 2, Child: []string{os.Args[0], "-test.run=^TestLoopLaunchChildHelper$", "--", "nonzero", record}})
	if err != nil {
		t.Fatalf("LoopExecute: %v", err)
	}
	if report.Outcome != "child_failed" || report.LastIteration == nil || report.LastIteration.TaskID != "T-001-ready" || report.IterationsCompleted != 1 {
		t.Fatalf("report = %+v, want one failed child", report)
	}
	if report.LastIteration.Outcome != "child_failed" || report.LastIteration.Child.ExitCode == nil || *report.LastIteration.Child.ExitCode == 0 || len(report.MutationViolations) != 0 {
		t.Fatalf("report = %+v, want nonzero child exit without mutation violations", report)
	}
	if report.RemainingTask != nil || report.NextAction == "" {
		t.Fatalf("report recovery shape = %+v", report)
	}
}

func TestLoopExecuteRejectsGitConfigurationMutation(t *testing.T) {
	clearLoopChildEnvironment(t)
	t.Setenv("GO_WANT_LOOP_CHILD", "1")
	repo, svc := loopFixture(t)
	writeTask(t, repo, "T-001-ready", "Ready", "todo", "high", "specs/v0.1.0.md#summary", nil)
	taskPath := filepath.Join(repo, "planning", "tasks", "T-001-ready.md")
	writeFile(t, taskPath, strings.Replace(string(readBytes(t, taskPath)), "updated_at:", "loop_policy: allow\nloop_reason: test execution\nupdated_at:", 1))
	if _, err := svc.Repair(RepairInput{Apply: true}); err != nil {
		t.Fatalf("repair loop fixture: %v", err)
	}
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "allow task")

	report, err := svc.LoopExecute(context.Background(), LoopInvocation{MaxIterations: 1, Child: []string{os.Args[0], "-test.run=^TestLoopLaunchChildHelper$", "--", "mutate-git-config", filepath.Join(t.TempDir(), "record")}})
	if err != nil {
		t.Fatalf("LoopExecute: %v", err)
	}
	if report.Outcome != "invalid_postflight" || !hasLoopIntegrityCode(report.MutationViolations, "git_config_changed") {
		t.Fatalf("report = %+v, want invalid Git configuration postflight", report)
	}
}

func TestLoopChildStartViolationsReportOnlyUnexplainedStdinFailure(t *testing.T) {
	zero, seven, broken := 0, 7, errors.New("broken pipe")
	for name, tc := range map[string]struct {
		execution loopChildExecution
		code      string
	}{
		"clean exit":     {loopChildExecution{ExitCode: &zero, StdinError: broken}, "child_stream_failed"},
		"stopped child":  {loopChildExecution{ExitCode: &seven, Signal: "terminated", StdinError: broken}, "child_stream_failed"},
		"nonzero exit":   {loopChildExecution{ExitCode: &seven, StdinError: broken}, ""},
		"timeout":        {loopChildExecution{TimedOut: true, Signal: "killed", StdinError: broken}, ""},
		"output failure": {loopChildExecution{ExitCode: &seven, StdoutError: broken}, "child_stream_failed"},
	} {
		got := loopChildStartViolations(tc.execution)
		if tc.code == "" && len(got) != 0 || tc.code != "" && !hasLoopIntegrityCode(got, tc.code) {
			t.Errorf("%s: violations = %+v, want %q", name, got, tc.code)
		}
	}
}

func TestLoopExecuteAcceptsUnverifiedLifecycle(t *testing.T) {
	clearLoopChildEnvironment(t)
	t.Setenv("GO_WANT_LOOP_CHILD", "1")
	binary := buildTaskrailExecutable(t)
	previous := loopExecutablePath
	loopExecutablePath = func() (string, error) { return binary, nil }
	t.Cleanup(func() { loopExecutablePath = previous })
	for _, test := range []struct{ action, outcome string }{
		{"start", "no_progress"},
		{"block", "no_progress"},
		{"complete", "completed_unverified"},
	} {
		t.Run(test.action, func(t *testing.T) {
			repo, svc := loopFixture(t)
			writeTask(t, repo, "T-001-ready", "Ready", "todo", "high", "specs/v0.1.0.md#summary", nil)
			if _, err := svc.MutateTaskLoopPolicy(LoopPolicyMutationInput{TaskID: "T-001-ready", Operation: LoopPolicyAllow, Reason: "exercise lifecycle"}); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.Repair(RepairInput{Apply: true}); err != nil {
				t.Fatal(err)
			}
			template := []byte("Implement {{TASK_ID}}.\n" + strings.Repeat("Lifecycle child must consume its prompt.\n", 4096))
			writeFile(t, filepath.Join(repo, ".taskrail", "prompts", "v1", "task-implementation.md"), string(template))
			runGit(t, repo, "add", ".")
			runGit(t, repo, "commit", "-m", "allow task")
			head := strings.TrimSpace(gitOutput(t, repo, "rev-parse", "HEAD"))
			child := []string{os.Args[0], "-test.run=^TestLoopLaunchChildHelper$", "--", "delegate-unverified", filepath.Join(t.TempDir(), "record"), test.action}
			report, err := svc.LoopExecute(context.Background(), LoopInvocation{MaxIterations: 1, Child: child, AllowPromptOverrideSHA256: promptDigest(template)})
			if err != nil {
				t.Fatal(err)
			}
			if report.Outcome != test.outcome || report.LastIteration == nil || report.LastIteration.LifecycleCandidate == nil || *report.LastIteration.LifecycleCandidate != test.outcome || len(report.MutationViolations) != 0 {
				t.Fatalf("report = %+v, child = %+v, want %s without integrity violations", report, report.LastIteration, test.outcome)
			}
			requireLoopReportContract(t, report)
			if !report.Git.Clean || report.Git.HeadBefore != head || report.Git.HeadAfter == head || len(report.Git.Commits) != 1 {
				t.Fatalf("Git = %+v, want one clean lifecycle commit", report.Git)
			}
		})
	}
}

func TestLoopExecuteDeliversLocalLifecycleWithOneProductCommit(t *testing.T) {
	clearLoopChildEnvironment(t)
	t.Setenv("GO_WANT_LOOP_CHILD", "1")
	binary := buildTaskrailExecutable(t)
	previous := loopExecutablePath
	loopExecutablePath = func() (string, error) { return binary, nil }
	t.Cleanup(func() { loopExecutablePath = previous })
	source := realGitRepo(t)
	repo := filepath.Join(t.TempDir(), "local-loop")
	runGit(t, source, "worktree", "add", "-b", "local-loop", repo)
	runGit(t, source, "config", "user.name", "Release Agent") // configured before the run, so not invented (T-632)
	requireRecoveryDirectoryDurability(t, repo)
	initialHead := strings.TrimSpace(gitOutput(t, repo, "rev-parse", "HEAD"))
	initial := newTestService(t, repo, time.Now())
	if _, err := initial.Init(InitInput{Local: true}); err != nil {
		t.Fatalf("init local: %v", err)
	}
	svc, err := NewService(repo)
	if err != nil {
		t.Fatalf("discover local service: %v", err)
	}
	if _, err := svc.CreateTask(CreateTaskInput{Title: "Deliver local product", SpecRef: "specs/v0.1.0.md#summary"}); err != nil {
		t.Fatalf("create local task: %v", err)
	}
	tasks, err := svc.loadTasks()
	if err != nil || len(tasks) != 1 {
		t.Fatalf("load local task: tasks=%+v err=%v", tasks, err)
	}
	taskID := tasks[0].Frontmatter.ID
	if _, err := svc.MutateTaskLoopPolicy(LoopPolicyMutationInput{TaskID: taskID, Operation: LoopPolicyAllow, Reason: "exercise local delivery"}); err != nil {
		t.Fatalf("allow local task: %v", err)
	}

	template := []byte("Implement {{TASK_ID}}.\n" + strings.Repeat("Lifecycle child must consume its prompt.\n", 4096))
	writeFile(t, filepath.Join(svc.paths.PromptsDir, "v1", "task-implementation.md"), string(template))
	child := []string{os.Args[0], "-test.run=^TestLoopLaunchChildHelper$", "--", "delegate-local-lifecycle", filepath.Join(t.TempDir(), "record"), taskID}
	report, err := svc.LoopExecute(context.Background(), LoopInvocation{MaxIterations: 1, Child: child, AllowPromptOverrideSHA256: promptDigest(template)})
	if err != nil {
		t.Fatalf("LoopExecute: %v", err)
	}
	if report.Outcome != "no_work" || report.LastIteration == nil || report.LastIteration.Outcome != "completed_pass" || report.Storage.Mode != string(StorageLocal) {
		t.Fatalf("local loop report = %+v, child = %+v", report, report.LastIteration)
	}
	requireLoopReportContract(t, report)
	if !report.Git.Clean || !report.Git.Descendant || len(report.Git.Commits) != 1 || report.Git.HeadBefore != initialHead || report.Git.HeadAfter == initialHead {
		t.Fatalf("local delivery evidence = %+v", report.Git)
	}
	if paths := strings.Fields(gitOutput(t, repo, "diff-tree", "--no-commit-id", "--name-only", "-r", report.Git.HeadAfter)); len(paths) != 1 || paths[0] != "product.txt" {
		t.Fatalf("local delivery paths = %v, want product.txt only", paths)
	}
	if status := gitOutput(t, repo, "status", "--porcelain=v1", "--untracked-files=all", "--ignore-submodules=none"); status != "" {
		t.Fatalf("local delivery left visible Git changes: %q", status)
	}
	if tracked := gitOutput(t, repo, "ls-files", ".taskrail"); tracked != "" {
		t.Fatalf("local delivery tracked Taskrail metadata: %q", tracked)
	}
	if validation, err := svc.Validate(); err != nil || !validation.Valid {
		t.Fatalf("validate delivered local lifecycle: %+v, %v", validation, err)
	}
	final, err := svc.loadTasks()
	if err != nil || len(final) != 1 || final[0].Frontmatter.Status != "completed" || final[0].Frontmatter.LastVerificationResult != "pass" {
		t.Fatalf("local task lifecycle = %+v, %v", final, err)
	}
}

// Each place that can record a process left behind must reach the operator
// (T-473). The survivor tests cover real integration children, checks, and adapters.
func TestLoopDiagnosticFindsEveryRemainingProcess(t *testing.T) {
	child := LoopIterationChild{MayRemain: true}
	uncontained := LoopCheckEvidence{uncontained: errors.New("held")}
	for name, diagnostic := range map[string]LoopDiagnostic{
		"sequential child": {LastIteration: &LoopIteration{Child: child}},
		"sequential check": {LastIteration: &LoopIteration{Check: &uncontained}},
		"worker":           {Parallel: &ParallelBatch{Workers: []ParallelWorker{{Child: child}}}},
		"review adapter":   {Parallel: &ParallelBatch{Delivery: ParallelDelivery{mayRemain: true}}},
	} {
		if !diagnostic.ProcessMayRemain() {
			t.Errorf("%s: remaining process not reported", name)
		}
	}
	contained := ParallelBatch{Workers: []ParallelWorker{{Check: &ParallelCheck{}}}}
	if (LoopDiagnostic{LastIteration: &LoopIteration{Check: &LoopCheckEvidence{}}, Parallel: &contained}).ProcessMayRemain() {
		t.Error("reported a remaining process without evidence")
	}
}
