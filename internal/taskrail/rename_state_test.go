package taskrail

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestRenameTaskRekeysActiveTaskPointers renames the active task after each
// command that writes a next_action naming it. The dry run must preview the moved
// current_task as valid: the pending id and the old pointer would disagree.
func TestRenameTaskRekeysActiveTaskPointers(t *testing.T) {
	t.Parallel()
	repo := seedFixtureRepo(t)
	writeTask(t, repo, "T-003-active", "Active", "todo", "high", "specs/v0.1.0.md#summary", nil)
	svc := newTestService(t, repo, time.Date(2026, 7, 16, 12, 0, 0, 0, time.UTC))
	stateFile := filepath.Join(repo, "planning", "STATE.md")

	rename := func(oldID, slug, wantNext string) {
		t.Helper()
		before := readBytes(t, stateFile)
		preview, err := svc.RenameTask(RenameTaskInput{OldID: oldID, Slug: slug, DryRun: true})
		if err != nil || !preview.Validation.Valid {
			t.Fatalf("dry-run rename of %s: validation=%+v err=%v", oldID, preview.Validation, err)
		}
		if got := readBytes(t, stateFile); got != before {
			t.Fatal("dry run wrote STATE.md")
		}
		if _, err := svc.RenameTask(RenameTaskInput{OldID: oldID, Slug: slug}); err != nil {
			t.Fatalf("rename %s: %v", oldID, err)
		}
		state, err := svc.loadState()
		if err != nil {
			t.Fatalf("load state: %v", err)
		}
		if want := "T-003-" + slug; state.Frontmatter.CurrentTask != want {
			t.Errorf("current_task = %q, want %q", state.Frontmatter.CurrentTask, want)
		}
		// repair renders both sides of its body diff, so check the text itself.
		if want := "- Task: `T-003-" + slug + "`"; !strings.Contains(state.Body, want) {
			t.Errorf("STATE.md body lacks %q:\n%s", want, state.Body)
		}
		if state.Frontmatter.NextAction != wantNext {
			t.Errorf("next_action = %q, want %q", state.Frontmatter.NextAction, wantNext)
		}
		if repair, err := svc.Repair(RepairInput{}); err != nil || len(repair.Changes)+len(repair.BodyDiff) != 0 {
			t.Errorf("repair after rename proposes %+v, body %+v (err %v), want none", repair.Changes, repair.BodyDiff, err)
		}
	}

	if _, err := svc.Start("T-003-active"); err != nil {
		t.Fatalf("start: %v", err)
	}
	rename("T-003-active", "running", "Implement T-003-running and run targeted tests")
	if _, err := svc.Next(); err != nil {
		t.Fatalf("next: %v", err)
	}
	rename("T-003-running", "paused", "Continue task T-003-paused")
}

// TestRenameTaskKeepsOtherNextActions guards against matching the old id as a
// substring: it is a prefix of other ids, and people write their own next_action.
func TestRenameTaskKeepsOtherNextActions(t *testing.T) {
	t.Parallel()
	for _, nextAction := range []string{
		"Continue task T-0031",
		"Implement T-003-other and run targeted tests",
		"Continue task T-003 after the review",
	} {
		t.Run(nextAction, func(t *testing.T) {
			t.Parallel()
			repo := seedFixtureRepo(t)
			writeTask(t, repo, "T-003", "Active", "in_progress", "high", "specs/v0.1.0.md#summary", nil)
			writeFixtureState(t, repo, "v0.1.0", "T-003", "Active", "in_progress")
			stateFile := filepath.Join(repo, "planning", "STATE.md")
			writeFile(t, stateFile, strings.Replace(readBytes(t, stateFile), "Start the next task", nextAction, 1))
			svc := newTestService(t, repo, time.Date(2026, 7, 16, 12, 0, 0, 0, time.UTC))

			if _, err := svc.RenameTask(RenameTaskInput{OldID: "T-003", Slug: "new"}); err != nil {
				t.Fatalf("rename: %v", err)
			}
			if _, got := idlePointers(t, svc); got != nextAction {
				t.Errorf("next_action = %q, want it unchanged", got)
			}
		})
	}
}

// TestRenameTaskRekeysBlockersLedger locks in that renaming a blocked task moves
// its blockers entry and a "Resolve blocker on" pointer to the new id, so unblock
// can clear it and the idle projection never reports a phantom blocker.
func TestRenameTaskRekeysBlockersLedger(t *testing.T) {
	t.Parallel()
	repo := seedFixtureRepo(t)
	writeTask(t, repo, "T-003-old", "Renamed", "todo", "high", "specs/v0.1.0.md#summary", nil)
	writeTask(t, repo, "T-004", "Other", "todo", "high", "specs/v0.1.0.md#summary", nil)
	svc := newTestService(t, repo, time.Date(2026, 7, 16, 12, 0, 0, 0, time.UTC))
	if _, err := svc.Block("T-004", "vendor"); err != nil {
		t.Fatalf("block T-004: %v", err)
	}
	if _, err := svc.Block("T-003-old", "waiting: on review"); err != nil {
		t.Fatalf("block T-003-old: %v", err)
	}

	if _, err := svc.RenameTask(RenameTaskInput{OldID: "T-003-old", Slug: "new"}); err != nil {
		t.Fatalf("rename: %v", err)
	}
	state, err := svc.loadState()
	if err != nil {
		t.Fatalf("load state: %v", err)
	}
	if want := []string{"T-004: vendor", "T-003-new: waiting: on review"}; !slices.Equal(state.Frontmatter.Blockers, want) {
		t.Errorf("blockers = %v, want %v", state.Frontmatter.Blockers, want)
	}
	if state.Frontmatter.NextAction != "Resolve blocker on T-003-new" {
		t.Errorf("next_action = %q, want Resolve blocker on T-003-new", state.Frontmatter.NextAction)
	}
	if preview, err := svc.Repair(RepairInput{}); err != nil || len(preview.Changes) != 0 {
		t.Errorf("repair after rename proposes %+v (err %v), want none", preview.Changes, err)
	}

	if _, err := svc.Unblock("T-003-new", ""); err != nil {
		t.Fatalf("unblock: %v", err)
	}
	if _, err := svc.Unblock("T-004", ""); err != nil {
		t.Fatalf("unblock T-004: %v", err)
	}
	if summary, next := idlePointers(t, svc); summary != "idle" || next != nextActionSelectEligible {
		t.Errorf("after unblocking both = (%q, %q), want idle and neutral", summary, next)
	}
}
