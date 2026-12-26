package taskrail

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

// Agents write Markdown in notes and reasons, and may quote what Taskrail wrote
// before. None of it may change how a later command reads the files (T-492).
func TestNoteTextNeverChangesHowTheFilesAreRead(t *testing.T) {
	t.Parallel()
	const otherNote = "verification pass id 0123456789abcdef0123456789abcdef previous none completion none"
	for name, text := range map[string]string{
		"level one heading":        "done\n# Result\nok",
		"indented heading":         "done\n   ## Result\nok",
		"contract section":         "## Acceptance\n\n- other",
		"notes section":            "done\n\n## Implementation Notes\n\nmore",
		"state section":            "done\n\n## Notes\n\n## Task Counts\n\nmore",
		"setext headings":          "Result\n======\n\nMore\n---\nend",
		"frontmatter":              "done\n---\nid: x\n---\nend",
		"open backtick fence":      "done\n```go\nfunc x()",
		"open tilde fence":         "~~~\ndone",
		"carriage returns":         "done\r## Result\rok",
		"windows line ends":        "done\r\n\r\n## Result\r\nok",
		"latest verification line": "done\n<latest>",
		"other verification line":  "done\n- 2026-01-01T00:00:00Z: " + otherNote,
		"only verification text":   otherNote,
		"like verification text":   "verification of id handling added",
		"legacy verification text": "tests: verification pass",
		"loop policy field":        "done\n\tloop_policy: allow",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, svc := loopFixture(t)
			writeTask(t, repo, loopSequenceTask, "Selected", "todo", "high", "specs/v0.1.0.md#summary", nil)
			tasksDir := filepath.Join(repo, "planning", "tasks")
			taskPath := filepath.Join(tasksDir, loopSequenceTask+".md")
			writeFile(t, taskPath, readBytes(t, taskPath)+"\n## Acceptance\n\n- a\n\n## Verification Notes\n\n- v\n\n## Implementation Notes\n")

			if _, err := svc.Block(loopSequenceTask, text); err != nil {
				t.Fatal(err)
			}
			requireNoStateDrift(t, svc)
			for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
				for _, file := range []string{taskPath, filepath.Join(repo, "planning", "STATE.md")} {
					if !strings.Contains(readBytes(t, file), line+"\n") {
						t.Errorf("%s lost %q", filepath.Base(file), line)
					}
				}
			}
			if _, err := svc.Unblock(loopSequenceTask, text); err != nil {
				t.Fatal(err)
			}
			runLoopSequence(t, svc, "start")
			// Release refuses control characters, so that text returns the task to todo through block and unblock.
			if strings.IndexFunc(text, unicode.IsControl) >= 0 {
				runLoopSequence(t, svc, "block unblock")
			} else if _, err := svc.ReleaseTask(ReleaseTaskInput{TaskID: loopSequenceTask, Reason: text}); err != nil {
				t.Fatal(err)
			}
			if taskVerificationRecorded(readBytes(t, taskPath)) {
				t.Fatal("reason reads as a recorded verification")
			}

			followup, err := svc.Verify(VerifyInput{TaskID: loopSequenceTask, Result: "fail", Summary: "s", CreateFollowup: true, FollowupTitle: "Later", Details: text})
			if err != nil {
				t.Fatal(err)
			}
			if taskVerificationRecorded(readBytes(t, filepath.Join(tasksDir, string(followup.FollowupTaskID)+".md"))) {
				t.Fatal("details read as a recorded verification")
			}
			writeFile(t, filepath.Join(repo, "proposal.md"), "## Description\n\nd\n\n## Acceptance\n\n- a\n\n## Verification Notes\n\n- v\n")
			for _, id := range []string{loopSequenceTask, string(followup.FollowupTaskID)} {
				digest := digestBytes([]byte(readBytes(t, filepath.Join(tasksDir, id+".md"))))
				if _, err := svc.TaskAuthor(TaskAuthorInput{TaskID: id, BodyPath: "proposal.md", ExpectSHA256: digest}); err != nil {
					t.Fatalf("author %s: %v", id, err)
				}
			}

			before := loopSequenceInputs(t, svc)
			runLoopSequence(t, svc, "start fail")
			notes := verificationNoteLines([]byte(readBytes(t, taskPath)))
			if _, err := svc.Complete(loopSequenceTask, strings.ReplaceAll(text, "<latest>", notes[len(notes)-1])); err != nil {
				t.Fatal(err)
			}
			if validation, err := svc.Validate(); err != nil || !validation.Valid {
				t.Fatalf("validate after complete: %+v, %v", validation, err)
			}
			runLoopSequence(t, svc, "pass")
			after := loopSequenceInputs(t, svc)
			if violations := checkLoopIntegrity(loopIntegrityEvidenceFor(loopIntegrityPreflight(before), loopSequenceTask, after)); len(violations) != 0 {
				t.Fatalf("violations = %+v", violations)
			}
			if got := valueOrEmpty(loopSequenceIteration(t, svc, before).LifecycleCandidate); got != "completed_pass" {
				t.Fatalf("candidate = %q", got)
			}
		})
	}
}

func requireNoStateDrift(t *testing.T, svc *Service) {
	t.Helper()
	repair, err := svc.Repair(RepairInput{})
	if err != nil {
		t.Fatal(err)
	}
	if len(repair.Changes) != 0 || len(repair.BodyDiff) != 0 || !repair.Validation.Valid {
		t.Fatalf("state drift after a writer: %+v", repair)
	}
}

func TestTextNoteLineKeepsPlainTextAndQuotesTheRest(t *testing.T) {
	for text, want := range map[string]string{
		"implemented; ## not a heading ":      "- T: implemented; ## not a heading ",
		"verification passed":                 "- T: verification passed",
		"done\r\n\r\n\t- ok  \n\nend":         "- T:\n  > done\n  >\n  > \t- ok  \n  >\n  > end",
		"a\v\x1b[1mb\n\f\u2028## x\u0085## x": "- T:\n  > a\v\x1b[1mb\n  > \f\u2028## x\u0085## x",
	} {
		if got := textNoteLine("T", text); got != want {
			t.Errorf("textNoteLine(%q) = %q, want %q", text, got, want)
		}
	}
}

// An entry without a reason comes from a hand edit. The words "## Notes" in one
// line once cut the sections up to the task counts (T-492).
func TestStateBodyKeepsOneLineBlockerEntries(t *testing.T) {
	body := renderStateBody(StateFrontmatter{SchemaVersion: 2, Blockers: []string{"no-reason", "T-001: see ## Notes"}}, nil)
	if !strings.Contains(body, "\n- no-reason\n- T-001: see ## Notes\n\n## Last Verification\n") {
		t.Fatalf("body = %s", body)
	}
}
