package taskrail

import (
	"path"
	"path/filepath"
	"strings"
	"testing"
)

const loopSequenceTask = "T-001-selected"

// The writers append a missing field and keep a present one in place, so the
// field order in a task file depends on the commands that ran (T-488).
func TestLoopIntegrityAcceptsEveryLifecycleSequence(t *testing.T) {
	for _, test := range []struct {
		before, child, candidate string
	}{
		{"", "start complete pass pass", "completed_pass"},
		{"", "start complete pass fail", "completed_audit_fail"},
		{"", "start complete pass fail pass", "completed_pass"},
		{"", "start fail complete", "completed_unverified"},
		{"", "start block fail fail", "blocked_fail"},
		{"fail", "start complete", "completed_unverified"},
		{"fail", "start complete pass", "completed_pass"},
		{"fail", "start fail complete pass", "completed_pass"},
		{"", "start fail complete-silent fail pass", "completed_pass"},
		{"", "start fail fail complete-quote pass", "completed_pass"},
		// An older version left an open fence, which hides every later note.
		{"old-fence", "start fail fail complete pass pass", "completed_pass"},
	} {
		t.Run(test.before+"/"+test.child, func(t *testing.T) {
			repo, svc := loopFixture(t)
			writeTask(t, repo, loopSequenceTask, "Selected", "todo", "high", "specs/v0.1.0.md#summary", nil)
			runLoopSequence(t, svc, test.before)
			before := loopSequenceInputs(t, svc)
			runLoopSequence(t, svc, test.child)
			after := loopSequenceInputs(t, svc)

			preflight := loopIntegrityPreflight(before)
			if violations := checkLoopIntegrity(loopIntegrityEvidenceFor(preflight, loopSequenceTask, after)); len(violations) != 0 {
				t.Fatalf("violations = %+v", violations)
			}
			iteration := loopSequenceIteration(t, svc, before)
			if got := valueOrEmpty(iteration.LifecycleCandidate); got != test.candidate {
				t.Fatalf("candidate = %q, want %q", got, test.candidate)
			}
			if test.candidate == "completed_audit_fail" &&
				(iteration.ObservedCompletionID != nil || valueOrEmpty(iteration.AuditPassVerificationID) == "" ||
					valueOrEmpty(iteration.AuditPassVerificationID) != valueOrEmpty(iteration.VerificationPreviousIDAfter) ||
					valueOrEmpty(iteration.AuditPassObservedCompletionID) != valueOrEmpty(iteration.CompletionIDAfter)) {
				t.Fatalf("audit fields = %+v", iteration)
			}
		})
	}
}

func TestLoopIntegrityRejectsOtherEditsAfterRepeatedVerification(t *testing.T) {
	repo, svc := loopFixture(t)
	writeTask(t, repo, loopSequenceTask, "Selected", "todo", "high", "specs/v0.1.0.md#summary", nil)
	taskPath := filepath.Join(repo, "planning", "tasks", loopSequenceTask+".md")
	writeFile(t, taskPath, strings.Replace(readBytes(t, taskPath), "priority: high", "priority: high # keep", 1))
	runLoopSequence(t, svc, "fail fail")
	before := []byte(readBytes(t, taskPath))
	if validSelectedTaskMutation(before, []byte(strings.Replace(string(before), "last_verification_result: fail", "last_verification_result: pass", 1))) {
		t.Fatal("result edited without a verification accepted")
	}
	runLoopSequence(t, svc, "start complete pass pass")
	after := readBytes(t, taskPath)
	if !validSelectedTaskMutation(before, []byte(after)) {
		t.Fatal("canonical lifecycle rejected")
	}
	line := func(field string) string {
		start := strings.Index(after, "\n"+field+":") + 1
		return after[start : start+strings.Index(after[start:], "\n")+1]
	}
	previous := line("last_verification_previous_id")
	completion, bound := line("completion_id"), line("last_verified_completion_id")
	for name, mutated := range map[string]string{
		"title":             strings.Replace(after, "title: Selected", "title: Different", 1),
		"unknown field":     strings.Replace(after, previous, previous+"extra: 1\n", 1),
		"comment":           strings.Replace(after, "# keep", "# edited", 1),
		"lifecycle comment": strings.Replace(after, previous, strings.TrimSuffix(previous, "\n")+" # note\n", 1),
		"multi-line result": strings.Replace(after, "last_verification_result: pass", `last_verification_result: "pass\n"`, 1),
		"previous moved up": strings.Replace(strings.Replace(after, previous, "", 1), line("last_verification_id"), line("last_verification_id")+previous, 1),
		"unreachable order": strings.Replace(strings.NewReplacer(completion, "", bound, "").Replace(after), previous, previous+completion+bound, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if mutated == after {
				t.Fatal("mutation target missing")
			}
			if validSelectedTaskMutation(before, []byte(mutated)) {
				t.Fatalf("accepted:\n%s", mutated)
			}
		})
	}
}

// Completion clears the verification tuple, so these reports are outside the
// chain that starts at the task's latest verification.
func TestLoopIntegrityRefusesUnprovenReportsAroundCompletion(t *testing.T) {
	const selected = "planning/tasks/" + loopSequenceTask + ".md"
	for _, test := range []struct {
		name, child string
		edit        func(t *testing.T, svc *Service, after map[string][]byte)
	}{
		{"contradicted note", "start fail complete pass", func(_ *testing.T, _ *Service, after map[string][]byte) {
			after[selected] = []byte(strings.Replace(string(after[selected]), ": verification fail id", ": verification pass id", 1))
		}},
		{"incomplete report", "start fail complete pass", func(_ *testing.T, _ *Service, after map[string][]byte) {
			delete(after, loopNotedReportDir(after, selected, 0)+"/plan.md")
		}},
		{"missing successor", "start fail fail complete pass", func(_ *testing.T, _ *Service, after map[string][]byte) {
			deleteLoopNotedReport(after, selected, 1)
		}},
		{"missing audited pass", "start fail complete pass pass", func(_ *testing.T, _ *Service, after map[string][]byte) {
			deleteLoopNotedReport(after, selected, 1)
		}},
		{"rewritten boundary note", "start fail complete pass", func(_ *testing.T, _ *Service, after map[string][]byte) {
			after[selected] = []byte(strings.Replace(string(after[selected]), ": verification pass id", ": verification fail id", 1))
		}},
		{"cycle before completion", "start fail complete pass", func(_ *testing.T, _ *Service, after map[string][]byte) {
			id := strings.Fields(verificationNoteLines(after[selected])[0])[5]
			report := loopNotedReportDir(after, selected, 0) + "/report.json"
			after[report] = []byte(strings.Replace(string(after[report]), `"previous_verification_id": null`, `"previous_verification_id": "`+id+`"`, 1))
			after[selected] = []byte(strings.Replace(string(after[selected]), "id "+id+" previous none", "id "+id+" previous "+id, 1))
		}},
		// Validation reads only the place where a report belongs (T-491).
		{"report moved deeper", "start complete pass", func(_ *testing.T, _ *Service, after map[string][]byte) {
			dir := loopNotedReportDir(after, selected, 0)
			for _, name := range []string{"plan.md", "report.json", "report.md"} {
				after[path.Dir(dir)+"/moved/"+path.Base(dir)+"/"+name] = after[dir+"/"+name]
				delete(after, dir+"/"+name)
			}
		}},
		{"rolled back audit", "start complete pass", func(t *testing.T, svc *Service, after map[string][]byte) {
			runLoopSequence(t, svc, "fail")
			audited := loopSequenceInputs(t, svc)
			notes := verificationNoteLines(audited[selected])
			after[selected] = append(after[selected], notes[len(notes)-1]+"\n"...)
			for inputPath, data := range audited {
				if _, present := after[inputPath]; !present {
					after[inputPath] = data
				}
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo, svc := loopFixture(t)
			writeTask(t, repo, loopSequenceTask, "Selected", "todo", "high", "specs/v0.1.0.md#summary", nil)
			before := loopSequenceInputs(t, svc)
			runLoopSequence(t, svc, test.child)
			after := loopSequenceInputs(t, svc)
			test.edit(t, svc, after)
			violations := checkLoopIntegrity(loopIntegrityEvidenceFor(loopIntegrityPreflight(before), loopSequenceTask, after))
			if !hasLoopIntegrityCode(violations, "verification_artifact_created") {
				t.Fatalf("violations = %+v, want the unproven report refused", violations)
			}
		})
	}
}

func verificationNoteLines(task []byte) []string {
	var notes []string
	for _, line := range strings.Split(string(task), "\n") {
		if verificationRecord.MatchString(line) {
			notes = append(notes, line)
		}
	}
	return notes
}

// loopNotedReportDir finds the report directory that the task's nth note names.
func loopNotedReportDir(inputs map[string][]byte, selected string, n int) string {
	id := strings.Fields(verificationNoteLines(inputs[selected])[n])[5]
	for inputPath := range inputs {
		if strings.HasSuffix(inputPath, "-"+id+"/report.json") {
			return path.Dir(inputPath)
		}
	}
	return ""
}

func deleteLoopNotedReport(inputs map[string][]byte, selected string, n int) {
	dir := loopNotedReportDir(inputs, selected, n)
	for _, name := range []string{"plan.md", "report.json", "report.md"} {
		delete(inputs, dir+"/"+name)
	}
}

func runLoopSequence(t *testing.T, svc *Service, steps string) {
	t.Helper()
	for _, step := range strings.Fields(steps) {
		var err error
		switch step {
		case "start":
			_, err = svc.Start(loopSequenceTask)
		case "complete":
			_, err = svc.Complete(loopSequenceTask, "done")
		case "complete-silent":
			_, err = svc.Complete(loopSequenceTask, "")
		case "complete-quote":
			notes := verificationNoteLines(loopSequenceInputs(t, svc)["planning/tasks/"+loopSequenceTask+".md"])
			_, err = svc.Complete(loopSequenceTask, "fixed:\n"+notes[0])
		case "block":
			_, err = svc.Block(loopSequenceTask, "stuck")
		case "old-fence":
			taskPath := filepath.Join(svc.paths.TasksDir, loopSequenceTask+".md")
			writeFile(t, taskPath, readBytes(t, taskPath)+"\n## Implementation Notes\n\n- 2026-01-01T00:00:00Z: stuck\n```\n")
		case "unblock":
			_, err = svc.Unblock(loopSequenceTask, "ready")
		default:
			_, err = svc.Verify(VerifyInput{TaskID: loopSequenceTask, Result: step, Summary: "checked"})
		}
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
}

func loopSequenceInputs(t *testing.T, svc *Service) map[string][]byte {
	t.Helper()
	inputs, err := loopInputBytes(svc.paths)
	if err != nil {
		t.Fatal(err)
	}
	return inputs
}

func loopSequenceIteration(t *testing.T, svc *Service, before map[string][]byte) LoopIteration {
	t.Helper()
	task, state, reports, paths := svc.loopPostflightLifecycle(loopSequenceTask)
	planningDir, verifyDir := svc.loopManagedInputPaths()
	return deriveLoopLifecycle(loopLifecycleEvidence{TaskID: loopSequenceTask, StatusBefore: "todo", Task: task, State: state, Reports: reports,
		PreflightVerificationIDs: loopFrozenVerificationIDsSet(before, planningDir, verifyDir),
		VerificationPaths:        loopVerificationPathEvidence{Final: paths}, Validation: svc.loopPostflightValidation()})
}
