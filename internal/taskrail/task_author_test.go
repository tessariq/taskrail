package taskrail

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tessariq/taskrail/internal/repolock"
)

func TestTaskAuthorPreviewAndApplyOnlyReplaceReviewedSections(t *testing.T) {
	repo := realGitRepo(t)
	seedFixtureTree(t, repo)
	writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker("committed", "specs", "planning"))
	upgradeStateFixtureToSchema2(t, filepath.Join(repo, "planning", "STATE.md"))
	writeAuthorableTask(t, repo)
	taskPath := filepath.Join(repo, "planning", "tasks", "T-215-author.md")
	before, err := os.ReadFile(taskPath)
	if err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(repo, "planning", "STATE.md")
	stateBefore, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	proposal := filepath.Join(repo, "proposal.md")
	writeFile(t, proposal, "## Description\n\nApply the reviewed outcome.\n\n## Acceptance\n\n- The operator sees the reviewed change.\n\n## Verification Notes\n\n- Run the focused service test.\n")
	svc, err := NewService(repo)
	if err != nil {
		t.Fatal(err)
	}
	input := TaskAuthorInput{TaskID: "T-215-author", BodyPath: "proposal.md", ExpectSHA256: digestRaw(before)}
	preview, err := svc.TaskAuthor(TaskAuthorInput{TaskID: input.TaskID, BodyPath: input.BodyPath, ExpectSHA256: input.ExpectSHA256, DryRun: true})
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if preview.Applied || !preview.Validation.Valid || preview.TaskSHA256Before != input.ExpectSHA256 || preview.TaskSHA256After == input.ExpectSHA256 || !strings.Contains(preview.Diff, "--- planning/tasks/T-215-author.md\n+++ planning/tasks/T-215-author.md\n") {
		t.Fatalf("preview = %+v", preview)
	}
	if strings.Contains(preview.Diff, "-id: T-215-author") || strings.Contains(preview.Diff, "+loop_policy: hold") {
		t.Fatalf("diff includes unchanged managed bytes:\n%s", preview.Diff)
	}
	if got, err := os.ReadFile(taskPath); err != nil || string(got) != string(before) {
		t.Fatalf("preview task bytes = %q, err=%v", got, err)
	}
	if got, err := os.ReadFile(statePath); err != nil || string(got) != string(stateBefore) {
		t.Fatalf("preview state bytes = %q, err=%v", got, err)
	}

	applied, err := svc.TaskAuthor(input)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if !applied.Applied || applied.TaskSHA256Before != preview.TaskSHA256Before || applied.TaskSHA256After != preview.TaskSHA256After || applied.Diff != preview.Diff {
		t.Fatalf("apply = %+v, preview = %+v", applied, preview)
	}
	after, err := os.ReadFile(taskPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(after), string(mustReadFile(t, proposal))) || !strings.HasSuffix(string(after), "## Implementation Notes\n") {
		t.Fatalf("applied task = %q", after)
	}
	if got, err := os.ReadFile(statePath); err != nil || string(got) != string(stateBefore) {
		t.Fatalf("apply state bytes = %q, err=%v", got, err)
	}
}

func TestTaskAuthorRefusesInvalidProposalAndStaleDigestWithoutWriting(t *testing.T) {
	for _, test := range []struct {
		name     string
		proposal string
		digest   string
		code     string
	}{
		{"open fence", "## Description\n\nBody.\n\n## Acceptance\n\n- Works.\n\n## Verification Notes\n\n```sh\ngo test\n", "", MachineCodeInvalidProposal},
		{"extra heading", "## Description\n\nBody.\n\n## Acceptance\n\n- Works.\n\n## Verification Notes\n\n- Test.\n\n## Other\n\nNo.\n", "", MachineCodeInvalidProposal},
		{"stale digest", "## Description\n\nBody.\n\n## Acceptance\n\n- Works.\n\n## Verification Notes\n\n- Test.\n", strings.Repeat("a", 64), MachineCodeWriteConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := realGitRepo(t)
			seedFixtureTree(t, repo)
			writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker("committed", "specs", "planning"))
			upgradeStateFixtureToSchema2(t, filepath.Join(repo, "planning", "STATE.md"))
			writeAuthorableTask(t, repo)
			taskPath := filepath.Join(repo, "planning", "tasks", "T-215-author.md")
			before := mustReadFile(t, taskPath)
			proposal := filepath.Join(repo, "proposal.md")
			writeFile(t, proposal, test.proposal)
			digest := cmp.Or(test.digest, digestRaw(before))
			svc, err := NewService(repo)
			if err != nil {
				t.Fatal(err)
			}
			for _, dryRun := range []bool{true, false} {
				_, err = svc.TaskAuthor(TaskAuthorInput{TaskID: "T-215-author", BodyPath: "proposal.md", ExpectSHA256: digest, DryRun: dryRun})
				if err == nil || MachineFailureFor(err).Code != test.code {
					t.Fatalf("TaskAuthor(dry run %t) error = %v, code = %q, want %q", dryRun, err, MachineFailureFor(err).Code, test.code)
				}
			}
			if got := mustReadFile(t, taskPath); string(got) != string(before) {
				t.Fatalf("task changed after refusal:\n%s", got)
			}
		})
	}
}

func TestTaskAuthorRefusesDelegatedInvocationWithoutWriting(t *testing.T) {
	storages := []struct {
		name  string
		setup func(t *testing.T) (*Service, string)
	}{
		{"committed", func(t *testing.T) (*Service, string) {
			repo := realGitRepo(t)
			seedFixtureTree(t, repo)
			writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker("committed", "specs", "planning"))
			upgradeStateFixtureToSchema2(t, filepath.Join(repo, "planning", "STATE.md"))
			writeAuthorableTask(t, repo)
			svc, err := NewService(repo)
			if err != nil {
				t.Fatal(err)
			}
			return svc, repo
		}},
		{"local", localWriterFixture},
	}
	delegations := []struct {
		name string
		set  func(t *testing.T, svc *Service)
	}{
		{"invalid", func(t *testing.T, _ *Service) { t.Setenv("TASKRAIL_DELEGATION_TOKEN", "child-token") }},
		{"valid", func(t *testing.T, svc *Service) { setValidLoopDelegation(t, svc, "T-215-author") }},
	}
	for _, storage := range storages {
		for _, delegation := range delegations {
			for _, dryRun := range []bool{true, false} {
				t.Run(storage.name+"/"+delegation.name+"/"+map[bool]string{true: "preview", false: "apply"}[dryRun], func(t *testing.T) {
					svc, repo := storage.setup(t)
					delegation.set(t, svc)
					before := snapshotTree(t, repo)
					lockBefore := snapshotLockFile(t, svc)

					_, err := svc.TaskAuthor(TaskAuthorInput{TaskID: "T-215-author", BodyPath: "proposal.md", ExpectSHA256: strings.Repeat("a", 64), DryRun: dryRun})
					if err == nil || MachineFailureFor(err).Code != MachineCodeDelegatedRefused {
						t.Fatalf("delegated task author = %v, want delegated_write_refused", err)
					}
					if got := snapshotTree(t, repo); !mapEqual(got, before) {
						t.Fatal("delegated task author changed repository bytes")
					}
					if got := snapshotLockFile(t, svc); got != lockBefore {
						t.Fatal("delegated task author changed lock bytes")
					}
				})
			}
		}
	}
}

func TestTaskAuthorDirectContentionReturnsLockHeld(t *testing.T) {
	for _, storage := range []struct {
		name  string
		setup func(t *testing.T) (*Service, string)
	}{
		{"committed", func(t *testing.T) (*Service, string) {
			repo := realGitRepo(t)
			seedFixtureTree(t, repo)
			writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker("committed", "specs", "planning"))
			upgradeStateFixtureToSchema2(t, filepath.Join(repo, "planning", "STATE.md"))
			writeAuthorableTask(t, repo)
			svc, err := NewService(repo)
			if err != nil {
				t.Fatal(err)
			}
			return svc, repo
		}},
		{"local", localWriterFixture},
	} {
		t.Run(storage.name, func(t *testing.T) {
			svc, _ := storage.setup(t)
			lock := acquireDirectTestLock(t, svc)
			before := snapshotLockFile(t, svc)

			_, err := svc.TaskAuthor(TaskAuthorInput{TaskID: "T-215-author", BodyPath: "proposal.md", ExpectSHA256: strings.Repeat("a", 64)})
			if err == nil || MachineFailureFor(err).Code != MachineCodeLockHeld {
				t.Fatalf("contended task author = %v, want lock_held", err)
			}
			if got := snapshotLockFile(t, svc); got != before {
				t.Fatal("contended task author changed lock bytes")
			}
			if err := lock.Release(); err != nil {
				t.Fatalf("release direct lock: %v", err)
			}
		})
	}
}

func acquireDirectTestLock(t *testing.T, svc *Service) *repolock.Lock {
	t.Helper()
	lock, err := repolock.Acquire(context.Background(), repolock.Request{
		Repository: svc.paths.LockRepository(),
		Command:    "test",
		Capability: repolock.Capability{Commands: []string{"test"}},
	})
	if err != nil {
		t.Fatalf("acquire direct test lock: %v", err)
	}
	t.Cleanup(func() { _ = lock.Release() })
	return lock
}

func snapshotLockFile(t *testing.T, svc *Service) string {
	t.Helper()
	data, err := os.ReadFile(repolock.LockPath(svc.paths.LockRepository()))
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatalf("read lock file: %v", err)
	}
	return string(data)
}

func setValidLoopDelegation(t *testing.T, svc *Service, selectedTask string) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve test executable: %v", err)
	}
	lock, err := repolock.Acquire(context.Background(), repolock.Request{
		Repository:    svc.paths.LockRepository(),
		Command:       "loop",
		TransactionID: "0123456789abcdef0123456789abcdef",
		Capability: repolock.Capability{
			Commands:     []string{"loop"},
			SelectedTask: selectedTask,
			Writes:       svc.loopDelegationGrant(selectedTask).Writes,
		},
		ExecutablePath: executable,
	})
	if err != nil {
		t.Fatalf("acquire delegating lock: %v", err)
	}
	t.Cleanup(func() { _ = lock.Release() })
	delegation, err := lock.Delegation()
	if err != nil {
		t.Fatalf("delegate loop lock: %v", err)
	}
	t.Setenv("TASKRAIL", executable)
	t.Setenv("TASKRAIL_DELEGATION_ID", "0123456789abcdef0123456789abcdef")
	t.Setenv("TASKRAIL_DELEGATION_TOKEN", delegation.Token)
	t.Setenv("TASKRAIL_EXECUTABLE_SHA256", delegation.ExecutableSHA256)
}

func TestTaskAuthorRejectsNonTodoArtifactProposalAndLateTaskChange(t *testing.T) {
	for _, test := range []struct {
		name   string
		status string
		body   string
		race   bool
		code   string
	}{
		{"non todo", "in_progress", "proposal.md", false, MachineCodeInvalidStatus},
		{"artifact body", "todo", "planning/artifacts/proposal.md", false, MachineCodeInvalidProposal},
		{"late task change", "todo", "proposal.md", true, MachineCodeWriteConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := realGitRepo(t)
			seedFixtureTree(t, repo)
			writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker("committed", "specs", "planning"))
			upgradeStateFixtureToSchema2(t, filepath.Join(repo, "planning", "STATE.md"))
			writeAuthorableTask(t, repo)
			taskPath := filepath.Join(repo, "planning", "tasks", "T-215-author.md")
			if test.status != "todo" {
				writeFile(t, taskPath, strings.Replace(string(mustReadFile(t, taskPath)), "status: todo", "status: "+test.status, 1))
			}
			proposalPath := filepath.Join(repo, filepath.FromSlash(test.body))
			writeFile(t, proposalPath, "## Description\n\nBody.\n\n## Acceptance\n\n- Works.\n\n## Verification Notes\n\n- Test.\n")
			before := mustReadFile(t, taskPath)
			svc, err := NewService(repo)
			if err != nil {
				t.Fatal(err)
			}
			if test.race {
				testHookWriterValidated = func() {
					writeFile(t, taskPath, string(before)+"\nconcurrent change\n")
				}
				t.Cleanup(func() { testHookWriterValidated = nil })
			}
			_, err = svc.TaskAuthor(TaskAuthorInput{TaskID: "T-215-author", BodyPath: test.body, ExpectSHA256: digestRaw(before)})
			if err == nil || MachineFailureFor(err).Code != test.code {
				t.Fatalf("TaskAuthor error = %v, code = %q, want %q", err, MachineFailureFor(err).Code, test.code)
			}
			if !test.race && string(mustReadFile(t, taskPath)) != string(before) {
				t.Fatal("refused author request changed task bytes")
			}
		})
	}
}

func TestTaskAuthorRefusesUnmodeledCorpusChangeBeforeTransactionSnapshot(t *testing.T) {
	repo := realGitRepo(t)
	seedFixtureTree(t, repo)
	writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker("committed", "specs", "planning"))
	upgradeStateFixtureToSchema2(t, filepath.Join(repo, "planning", "STATE.md"))
	writeAuthorableTask(t, repo)
	writeFile(t, filepath.Join(repo, "planning", "tasks", "T-999-sentinel.md"), `---
id: T-999-sentinel
title: Sentinel
status: todo
priority: low
spec_ref: specs/v0.1.0.md#summary
dependencies: []
updated_at: "2026-08-17T09:00:00Z"
sentinel_marker: original
---

# T-999-sentinel Sentinel
`)
	taskPath := filepath.Join(repo, "planning", "tasks", "T-215-author.md")
	taskBefore := mustReadFile(t, taskPath)
	statePath := filepath.Join(repo, "planning", "STATE.md")
	stateBefore := mustReadFile(t, statePath)
	sentinel := filepath.Join(repo, "planning", "tasks", "T-999-sentinel.md")
	writeFile(t, filepath.Join(repo, "proposal.md"), "## Description\n\nUpdated body.\n\n## Acceptance\n\n- Works.\n\n## Verification Notes\n\n- Test.\n")
	svc, err := NewService(repo)
	if err != nil {
		t.Fatal(err)
	}
	installWriterCandidateBuiltHook(t, func() {
		writeFile(t, sentinel, strings.Replace(string(mustReadFile(t, sentinel)), "sentinel_marker: original", "sentinel_marker: externally-updated", 1))
	})

	_, err = svc.TaskAuthor(TaskAuthorInput{TaskID: "T-215-author", BodyPath: "proposal.md", ExpectSHA256: digestRaw(taskBefore)})
	if err == nil || MachineFailureFor(err).Code != MachineCodeInvalidProposal {
		t.Fatalf("TaskAuthor with an unmodeled concurrent task edit = %v, want invalid_proposal", err)
	}
	if got := mustReadFile(t, taskPath); string(got) != string(taskBefore) {
		t.Fatalf("TaskAuthor published its candidate despite the conflict:\n%s", got)
	}
	if got := mustReadFile(t, statePath); string(got) != string(stateBefore) {
		t.Fatal("TaskAuthor changed state despite the conflict")
	}
	if got := string(mustReadFile(t, sentinel)); !strings.Contains(got, "sentinel_marker: externally-updated") {
		t.Fatalf("TaskAuthor overwrote the external task bytes:\n%s", got)
	}
}

// A body is accepted only if the headings after it stay headings for the readers
// that share the fence rule, such as the loop's check of the selected task (T-633).
func TestValidateTaskAuthorProposalJudgesFencesAsMarkdown(t *testing.T) {
	const proposal = "## Description\n\n%s\n\n## Acceptance\n\n- Works.\n\n## Verification Notes\n\n- Test.\n"
	for _, test := range []struct {
		name        string
		description string
		openLine    int
	}{
		{"backticks", "```sh\ngo test\n```", 0},
		{"tildes", "~~~\ngo test\n~~~", 0},
		{"longer closing fence", "```\ngo test\n`````", 0},
		{"shorter fence inside", "````md\n```sh\n````", 0},
		{"other fence inside", "~~~\n```\n~~~", 0},
		{"indented by three", "   ```\n   go test\n   ```", 0},
		{"indented by four is code", "    ```sh", 0},
		{"backtick in the info string", "```no fence```", 0},
		{"never closed", "```sh\ngo test", 3},
		{"never closed with CRLF", "~~~\r\ngo test\r\n", 3},
		{"never closed after a lone CR", "- Run:\r```sh\rgo test\n", 4},
		{"shorter closing fence", "````\ngo test\n```", 3},
		{"closed by the other character", "```\ngo test\n~~~", 3},
		{"text after the closing fence", "```\ngo test\n``` end", 3},
		{"closing fence indented by four", "```\ngo test\n    ```", 3},
		{"second fence open", "```\na\n```\n\n   ~~~\nb", 7},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := validateTaskAuthorProposal(fmt.Appendf(nil, proposal, test.description))
			if test.openLine == 0 {
				if err != nil {
					t.Fatalf("closed body refused: %v", err)
				}
				return
			}
			if want := fmt.Sprintf("code fence at line %d ", test.openLine); err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("error = %v, want containing %q", err, want)
			}
		})
	}
}

func TestTaskAuthorNamesTheOpenFenceThatHidesTargetSections(t *testing.T) {
	const task = "---\nid: T-1-a\n---\n\n# T-1-a A\n\n## Description\n\nBody.\r```sh\ngo test\n\n## Acceptance\n\n- Works.\n"
	_, _, err := authorTaskBytes([]byte(task), "T-1-a", []byte("## Description\n"))
	if err == nil || !strings.Contains(err.Error(), "code fence at line 10 ") {
		t.Fatalf("error = %v, want the line in the task file", err)
	}
}

// An LF body in a CRLF task leaves both line breaks in the file. Authoring it again
// then cut inside Implementation Notes, which lost notes and could open a fence (T-633).
func TestTaskAuthorKeepsNotesOfATaskWithMixedLineBreaks(t *testing.T) {
	notes := "## Implementation Notes\r\n\r\n```\r\n" + strings.Repeat("- Kept.\r\n", 20) + "```\r\n"
	task := []byte("---\r\nid: T-1-a\r\n---\r\n\r\n# T-1-a A\r\n\r\n## Description\r\n\r\nD.\r\n\r\n## Acceptance\r\n\r\nA.\r\n\r\n## Verification Notes\r\n\r\nV.\r\n\r\n" + notes)
	for run := 1; run <= 2; run++ {
		var err error
		task, _, err = authorTaskBytes(task, "T-1-a", []byte("## Description\n\nD.\n\n## Acceptance\n\nA.\n\n## Verification Notes\n\nV.\n"))
		if err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		if !strings.HasSuffix(string(task), notes) {
			t.Fatalf("run %d changed the notes:\n%q", run, task)
		}
	}
}

func TestTaskAuthorIgnoresScaffoldHeadingsInsideFencedTargetContent(t *testing.T) {
	repo := realGitRepo(t)
	seedFixtureTree(t, repo)
	writeFile(t, filepath.Join(repo, ".taskrail", "config.yml"), layout2Marker("committed", "specs", "planning"))
	upgradeStateFixtureToSchema2(t, filepath.Join(repo, "planning", "STATE.md"))
	writeAuthorableTask(t, repo)
	taskPath := filepath.Join(repo, "planning", "tasks", "T-215-author.md")
	before := strings.Replace(string(mustReadFile(t, taskPath)), "## Description\n\nFixture task.", "```markdown\n## Description\nexample only\n```\n\n## Description\n\nFixture task.", 1)
	writeFile(t, taskPath, before)
	writeFile(t, filepath.Join(repo, "proposal.md"), "## Description\n\nUpdated body.\n\n## Acceptance\n\n- Works.\n\n## Verification Notes\n\n- Test.\n")
	svc, err := NewService(repo)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.TaskAuthor(TaskAuthorInput{TaskID: "T-215-author", BodyPath: "proposal.md", ExpectSHA256: digestRaw([]byte(before))}); err != nil {
		t.Fatalf("TaskAuthor: %v", err)
	}
	after := string(mustReadFile(t, taskPath))
	if !strings.Contains(after, "```markdown\n## Description\nexample only\n```") || !strings.Contains(after, "## Description\n\nUpdated body.") || !strings.Contains(after, "## Implementation Notes\n") {
		t.Fatalf("authoring damaged fenced or preserved content:\n%s", after)
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeAuthorableTask(t *testing.T, repo string) {
	t.Helper()
	writeFile(t, filepath.Join(repo, "planning", "tasks", "T-215-author.md"), `---
id: T-215-author
title: Author
status: todo
priority: high
spec_ref: specs/v0.1.0.md#summary
dependencies: []
updated_at: "2026-03-31T00:00:00Z"
loop_policy: hold
loop_reason: "operator decision"
---

# T-215-author Author

## Description

Fixture task.

## Acceptance

- The fixture is valid.

## Verification Notes

- Run the fixture test.

## Implementation Notes
`)
}
