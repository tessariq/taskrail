package taskrail

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Renaming the last verified task left its old id in the state summary, so the
// repository became invalid while the rename reported it as valid (T-494).
func TestRenameTaskKeepsVerifiedStateValid(t *testing.T) {
	t.Parallel()
	const oldID, newID = "T-001-old", "T-001-new"
	verify := func(result string) func(*testing.T, *Service) {
		return func(t *testing.T, svc *Service) {
			t.Helper()
			if _, err := svc.Verify(VerifyInput{TaskID: oldID, Result: result, Summary: "checked"}); err != nil {
				t.Fatalf("verify %s: %v", result, err)
			}
		}
	}
	complete := func(t *testing.T, svc *Service) {
		t.Helper()
		if _, err := svc.Complete(oldID, "done"); err != nil {
			t.Fatalf("complete: %v", err)
		}
	}
	cases := []struct {
		name  string
		steps []func(*testing.T, *Service)
	}{
		{"bound pass", []func(*testing.T, *Service){complete, verify("pass")}},
		{"chained failure", []func(*testing.T, *Service){verify("fail"), verify("fail")}},
		{"cleared by complete", []func(*testing.T, *Service){verify("fail"), complete}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := seedFixtureRepo(t)
			writeTask(t, repo, oldID, "Renamed", "todo", "high", "specs/v0.1.0.md#summary", nil)
			svc := newTestService(t, repo, time.Date(2026, 7, 16, 12, 0, 0, 0, time.UTC))
			if _, err := svc.Start(oldID); err != nil {
				t.Fatalf("start: %v", err)
			}
			for _, step := range tc.steps {
				step(t, svc)
			}
			state, tasks, err := svc.loadStateAndTasks()
			if err != nil {
				t.Fatalf("load before rename: %v", err)
			}
			want, latest := state.Frontmatter, tasks[0].Frontmatter.LastVerificationID
			want.LastVerificationResult = strings.Replace(want.LastVerificationResult, " "+oldID+" ", " "+newID+" ", 1)

			// A later clock shows that the summary keeps the time of the verification.
			svc.now = func() time.Time { return time.Date(2026, 7, 16, 13, 0, 0, 0, time.UTC) }
			for _, dryRun := range []bool{true, false} {
				result, err := svc.RenameTask(RenameTaskInput{OldID: oldID, Slug: "new", DryRun: dryRun})
				if err != nil {
					t.Fatalf("rename (dry run %v): %v", dryRun, err)
				}
				if !result.Validation.Valid {
					t.Fatalf("rename (dry run %v) violations: %v", dryRun, result.Validation.Violations)
				}
				if got, err := svc.Validate(); err != nil || !got.Valid {
					t.Fatalf("validate after rename (dry run %v): %v (err %v)", dryRun, got.Violations, err)
				}
			}
			state, err = svc.loadState()
			if err != nil {
				t.Fatalf("load after rename: %v", err)
			}
			got := state.Frontmatter
			if got.LastVerificationResult != want.LastVerificationResult ||
				got.LastVerificationID != want.LastVerificationID ||
				got.LastVerificationPreviousID != want.LastVerificationPreviousID ||
				got.LastVerifiedCompletionID != want.LastVerifiedCompletionID {
				t.Errorf("state verification = %+v, want %+v", got, want)
			}

			// The reports stay under the old id, so the chain must continue without them.
			next, err := svc.Verify(VerifyInput{TaskID: newID, Result: "pass", Summary: "again"})
			if err != nil {
				t.Fatalf("verify after rename: %v", err)
			}
			if valueOrEmpty(next.PreviousVerificationID) != latest {
				t.Errorf("predecessor after rename = %q, want %q", valueOrEmpty(next.PreviousVerificationID), latest)
			}
			if got, err := svc.Validate(); err != nil || !got.Valid {
				t.Errorf("validate after the next verification: %v (err %v)", got.Violations, err)
			}
		})
	}
}

func TestRenameTaskLeavesOtherVerificationSummaryAlone(t *testing.T) {
	t.Parallel()
	repo := seedFixtureRepo(t)
	writeTask(t, repo, "T-1", "Renamed", "todo", "high", "specs/v0.1.0.md#summary", nil)
	writeTask(t, repo, "T-10", "Verified", "completed", "high", "specs/v0.1.0.md#summary", nil)
	svc := newTestService(t, repo, time.Date(2026, 7, 16, 12, 0, 0, 0, time.UTC))
	if _, err := svc.Verify(VerifyInput{TaskID: "T-10", Result: "pass", Summary: "checked"}); err != nil {
		t.Fatalf("verify: %v", err)
	}
	before, err := svc.loadState()
	if err != nil {
		t.Fatalf("load before rename: %v", err)
	}
	if _, err := svc.RenameTask(RenameTaskInput{OldID: "T-1", Slug: "new"}); err != nil {
		t.Fatalf("rename: %v", err)
	}
	after, err := svc.loadState()
	if err != nil {
		t.Fatalf("load after rename: %v", err)
	}
	if got, want := after.Frontmatter.LastVerificationResult, before.Frontmatter.LastVerificationResult; got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
}

// The rename must judge its candidate by the rules of validate, including those
// that read verification reports (T-494).
func TestRenameTaskReportsVerificationEvidenceViolations(t *testing.T) {
	t.Parallel()
	svc, repo := renameFixture(t)
	verified, err := svc.Verify(VerifyInput{TaskID: "T-002", Result: "fail", Summary: "checked"})
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	report := filepath.Join(repo, filepath.FromSlash(verified.ReportPath))
	writeFile(t, report, strings.Replace(readBytes(t, report), `"fail"`, `"pass"`, 1))
	want, err := svc.Validate()
	if err != nil || want.Valid {
		t.Fatalf("a contradicting report must be invalid: %+v (err %v)", want, err)
	}

	preview, err := svc.RenameTask(RenameTaskInput{OldID: "T-001", Slug: "base", DryRun: true})
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if !reflect.DeepEqual(preview.Validation.Violations, want.Violations) {
		t.Errorf("dry run violations = %v, want %v", preview.Validation.Violations, want.Violations)
	}
	if _, err := svc.RenameTask(RenameTaskInput{OldID: "T-001", Slug: "base"}); err == nil || MachineFailureFor(err).Code != MachineCodeValidationFailed {
		t.Errorf("rename = %v, want validation_failed", err)
	}
	if !fileExists(filepath.Join(repo, "planning", "tasks", "T-001.md")) {
		t.Error("the refused rename moved the task file")
	}
}

// The preview renames parsed dependencies, but the rename patches the file, so a
// layout the patch missed ended in a dangling edge reported as valid (T-494).
func TestRenameTaskRewritesEveryDependencyLayout(t *testing.T) {
	t.Parallel()
	const block = "dependencies: \n  - T-1\n  - T-10\n  - T-1,2\n"
	cases := []struct{ name, before, after string }{
		{"unindented", "dependencies:\n- T-1\n- T-10\n- T-1,2\n", "dependencies:\n- T-1-new\n- T-10\n- T-1,2\n"},
		{"quoted and commented", "dependencies:\n# T-1 first\n  - \"T-1\" # T-1\n  - 'T-10'\n  - T-1,2\n", "dependencies:\n# T-1 first\n  - \"T-1-new\" # T-1\n  - 'T-10'\n  - T-1,2\n"},
		{"multi-line flow", "dependencies: [\n  T-10, 'T-1,2',\nT-1, T-1 ]\n", "dependencies: [\n  T-10, 'T-1,2',\nT-1-new, T-1-new ]\n"},
		{"escaped", "dependencies: [\"T\\x2d1\"]\n", "dependencies: [\"T\\x2d1\"]\n"},
		{"shifted line", "x_note: \"\u2028\"\ndependencies: [ü, T-1, T-10]\n", "x_note: \"\u2028\"\ndependencies: [ü, T-1-new, T-10]\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := seedFixtureRepo(t)
			for _, id := range []string{"T-1", "T-10", "T-1,2", "ü"} {
				writeTask(t, repo, id, "Base", "completed", "high", "specs/v0.1.0.md#summary", nil)
			}
			writeTask(t, repo, "T-2", "Dependent", "todo", "high", "specs/v0.1.0.md#summary", []string{"T-1", "T-10", "T-1,2"})
			dependent := filepath.Join(repo, "planning", "tasks", "T-2.md")
			original := readBytes(t, dependent)
			if !strings.Contains(original, block) {
				t.Fatalf("fixture has no block list:\n%s", original)
			}
			writeFile(t, dependent, strings.Replace(original, block, tc.before, 1))
			svc := newTestService(t, repo, time.Date(2026, 7, 16, 12, 0, 0, 0, time.UTC))

			for _, dryRun := range []bool{true, false} {
				_, err := svc.RenameTask(RenameTaskInput{OldID: "T-1", Slug: "new", DryRun: dryRun})
				if refused := err != nil; refused != (tc.after == tc.before) {
					t.Fatalf("rename (dry run %v) = %v", dryRun, err)
				}
			}
			if got := readBytes(t, dependent); !strings.Contains(got, tc.after) {
				t.Errorf("dependent = %s, want it to contain %s", got, tc.after)
			}
			if got, err := svc.Validate(); err != nil || !got.Valid {
				t.Errorf("validate after rename: %v (err %v)", got.Violations, err)
			}
		})
	}
}

// The one-line patch of a field can damage unusual frontmatter, which left a
// broken task file behind a rename reported as valid (T-494).
func TestRenameTaskRefusesFrontmatterItCannotPatch(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, before, after string }{
		{"id on the next line", "\nid: ", "\nid:\n  "},
		{"lost field after mixed line endings", "Z\"\r\n---", "Z\"\nloop_policy: allow\nloop_reason: r\r\n---"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc, repo := renameFixture(t)
			path := filepath.Join(repo, "planning", "tasks", "T-001.md")
			original := readBytes(t, path)
			if strings.Contains(tc.before, "\r\n") {
				original = strings.ReplaceAll(original, "\n", "\r\n")
			}
			if !strings.Contains(original, tc.before) {
				t.Fatalf("fixture lacks %q:\n%s", tc.before, original)
			}
			original = strings.Replace(original, tc.before, tc.after, 1)
			writeFile(t, path, original)
			if got, err := svc.Validate(); err != nil || !got.Valid {
				t.Fatalf("fixture must be valid: %v (err %v)", got.Violations, err)
			}
			for _, dryRun := range []bool{true, false} {
				if _, err := svc.RenameTask(RenameTaskInput{OldID: "T-001", Slug: "base", DryRun: dryRun}); err == nil {
					t.Fatalf("rename (dry run %v) accepted a file it cannot patch", dryRun)
				}
			}
			if got := readBytes(t, path); got != original {
				t.Errorf("the refused rename changed the task:\n%s", got)
			}
		})
	}
}
