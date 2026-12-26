package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// statsJSON re-declares only the stats fields the acceptance criteria pin down.
type statsJSON struct {
	TotalTasks int `json:"total_tasks"`
	Statuses   []struct {
		Status  string  `json:"status"`
		Count   int     `json:"count"`
		Percent float64 `json:"percent"`
	} `json:"statuses"`
	BlockedRatio         float64 `json:"blocked_ratio"`
	RecordedBlockerCount int     `json:"recorded_blocker_count"`
	Coverage             struct {
		DecompositionPercent  *float64 `json:"decomposition_percent"`
		ImplementationPercent *float64 `json:"implementation_percent"`
		CoveredAreas          int      `json:"covered_areas"`
		ImplementedAreas      int      `json:"implemented_areas"`
		CoverableAreas        int      `json:"coverable_areas"`
		Areas                 []struct {
			Anchor      string `json:"anchor"`
			Covered     bool   `json:"covered"`
			Implemented bool   `json:"implemented"`
		} `json:"areas"`
	} `json:"coverage"`
	Dependencies struct {
		UnmetDependencyTaskCount int `json:"unmet_dependency_task_count"`
		LongestChain             int `json:"longest_chain"`
	} `json:"dependencies"`
}

// writeStatsTask drops a task with an explicit spec_ref and dependency list so
// stats smoke tests can seed a known dependency DAG.
func writeStatsTask(t *testing.T, root, id, status, specRef string, deps ...string) {
	t.Helper()
	depLine := "dependencies: []"
	if len(deps) > 0 {
		depLine = "dependencies: [" + strings.Join(deps, ", ") + "]"
	}
	content := strings.Join([]string{
		"---",
		"id: " + id,
		"title: Task " + id,
		"status: " + status,
		"priority: high",
		"spec_ref: " + specRef,
		depLine,
		`updated_at: "2026-07-09T00:00:00Z"`,
		"---",
		"",
		"# " + id,
		"",
		"Body.",
		"",
	}, "\n")
	path := filepath.Join(root, "planning", "tasks", id+".md")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write task %s: %v", id, err)
	}
}

func statusCountPercent(t *testing.T, report statsJSON, status string) (int, float64) {
	t.Helper()
	for _, s := range report.Statuses {
		if s.Status == status {
			return s.Count, s.Percent
		}
	}
	t.Fatalf("status %q missing from stats: %+v", status, report.Statuses)
	return 0, 0
}

// seedStatsDAG writes the Alpha-covering chain T-4 -> T-3 -> T-2 -> T-1
// (T-1 completed), giving 4 total tasks, a longest chain of 4, and two tasks
// (T-3, T-4) waiting on non-completed dependencies.
func seedStatsDAG(t *testing.T, root string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "specs", "v0.1.0.md"), []byte(coverageSmokeSpec), 0o644); err != nil {
		t.Fatalf("write spec: %v", err)
	}
	writeStatsTask(t, root, "T-1", "completed", "specs/v0.1.0.md#alpha")
	writeStatsTask(t, root, "T-2", "todo", "specs/v0.1.0.md#alpha", "T-1")
	writeStatsTask(t, root, "T-3", "todo", "specs/v0.1.0.md#alpha", "T-2")
	writeStatsTask(t, root, "T-4", "todo", "specs/v0.1.0.md#alpha", "T-3")
}

func TestStatsReportsMetricsAndStaysReadOnly(t *testing.T) {
	root := setupRepo(t)
	seedStatsDAG(t, root)

	before := readAllFiles(t, root)

	out, err := runRoot(t, "stats")
	if err != nil {
		t.Fatalf("stats: %v (output %q)", err, out)
	}
	for _, want := range []string{"tasks: 4 total", "longest chain 4", "unmet dependencies", "coverage: 50%"} {
		if !strings.Contains(out, want) {
			t.Errorf("human view missing %q: %q", want, out)
		}
	}

	after := readAllFiles(t, root)
	if len(before) != len(after) {
		t.Fatalf("stats changed the file set")
	}
	for path, content := range before {
		if after[path] != content {
			t.Errorf("stats mutated %s", path)
		}
	}
}

func TestStatsJSONMirrorsMetricsOnSeededDAG(t *testing.T) {
	root := setupRepo(t)
	seedStatsDAG(t, root)

	out, err := runRoot(t, "stats", "--json")
	if err != nil {
		t.Fatalf("stats --json: %v (output %q)", err, out)
	}
	var report statsJSON
	decodeMachineResult(t, out, &report)
	if report.TotalTasks != 4 {
		t.Errorf("total = %d, want 4", report.TotalTasks)
	}
	if count, pct := statusCountPercent(t, report, "todo"); count != 3 || pct != 75 {
		t.Errorf("todo = %d (%v%%), want 3 (75%%)", count, pct)
	}
	if count, pct := statusCountPercent(t, report, "completed"); count != 1 || pct != 25 {
		t.Errorf("completed = %d (%v%%), want 1 (25%%)", count, pct)
	}
	// T-3 and T-4 wait on non-completed deps; longest chain spans all 4 nodes.
	if report.Dependencies.UnmetDependencyTaskCount != 2 {
		t.Errorf("unmet dependency count = %d, want 2", report.Dependencies.UnmetDependencyTaskCount)
	}
	if report.Dependencies.LongestChain != 4 {
		t.Errorf("longest chain = %d, want 4", report.Dependencies.LongestChain)
	}
	if report.Coverage.DecompositionPercent == nil || *report.Coverage.DecompositionPercent != 50 {
		t.Errorf("decomposition percent = %v, want 50", report.Coverage.DecompositionPercent)
	}
	// Alpha is linked by a completed (T-1) plus three todo tasks, so it is
	// decomposed but not implemented → implementation 0/2 = 0%.
	if report.Coverage.ImplementationPercent == nil || *report.Coverage.ImplementationPercent != 0 {
		t.Errorf("implementation percent = %v, want 0", report.Coverage.ImplementationPercent)
	}
	if report.Coverage.ImplementedAreas != 0 {
		t.Errorf("implemented areas = %d, want 0", report.Coverage.ImplementedAreas)
	}
	if len(report.Coverage.Areas) == 0 {
		t.Errorf("expected a per-area coverage breakdown, got none")
	}
	for _, a := range report.Coverage.Areas {
		if a.Anchor == "alpha" && (!a.Covered || a.Implemented) {
			t.Errorf("alpha = covered %v implemented %v, want covered true implemented false", a.Covered, a.Implemented)
		}
	}
}

func TestStatsCoverageNAWhenNoCoverableAreas(t *testing.T) {
	root := setupRepo(t)
	// The starter spec now carries a coverable starter area (T-399), so the
	// N/A path needs an authored spec without `###` feature areas.
	if err := os.WriteFile(filepath.Join(root, "specs", "v0.1.0.md"), []byte(naSpec), 0o644); err != nil {
		t.Fatalf("write spec: %v", err)
	}

	out, err := runRoot(t, "stats")
	if err != nil {
		t.Fatalf("stats: %v (output %q)", err, out)
	}
	if !strings.Contains(out, "coverage: N/A") {
		t.Errorf("expected N/A coverage line: %q", out)
	}

	out, err = runRoot(t, "stats", "--json")
	if err != nil {
		t.Fatalf("stats --json: %v (output %q)", err, out)
	}
	var report statsJSON
	decodeMachineResult(t, out, &report)
	if report.Coverage.DecompositionPercent != nil {
		t.Errorf("decomposition_percent = %v, want nil", *report.Coverage.DecompositionPercent)
	}
}

func TestStatsHintsDegenerateAreaHeadings(t *testing.T) {
	root := setupRepo(t)
	if err := os.WriteFile(filepath.Join(root, "specs", "v0.1.0.md"), []byte(degenerateAreaSpec), 0o644); err != nil {
		t.Fatalf("write spec: %v", err)
	}
	writeCoverageTaskFile(t, root, "T-1", "todo", "specs/v0.1.0.md#alpha")

	out, err := runRoot(t, "stats")
	if err != nil {
		t.Fatalf("stats: %v (output %q)", err, out)
	}
	if !strings.Contains(out, "area heading issues: 2") || !strings.Contains(out, "coverage") {
		t.Errorf("expected an anchor-issue hint pointing at coverage: %q", out)
	}

	jsonOut, err := runRoot(t, "stats", "--json")
	if err != nil {
		t.Fatalf("stats --json: %v (output %q)", err, jsonOut)
	}
	if !strings.Contains(jsonOut, `"area_anchor_issue_count": 2`) {
		t.Errorf("expected area_anchor_issue_count: 2 in stats json: %q", jsonOut)
	}
}

func TestStatsActiveSpecScopesMetricsAndReportsIssues(t *testing.T) {
	root := setupRepo(t)
	if err := os.WriteFile(filepath.Join(root, "specs", "v0.2.0.md"), []byte("# Other\n\n## Summary\n"), 0o644); err != nil {
		t.Fatalf("write old spec: %v", err)
	}
	writeStatsTask(t, root, "T-1", "todo", "specs/v0.1.0.md#summary", "T-2")
	writeStatsTask(t, root, "T-2", "completed", "specs/v0.2.0.md#summary")
	writeStatsTask(t, root, "T-3", "todo", "specs/v0.2.0.md#summary")
	writeStatsTask(t, root, "T-4", "cancelled", "specs/v0.1.0.md#missing")
	writeStatsTask(t, root, "T-5", "todo", "malformed")
	writeStatsTask(t, root, "T-6", "todo", "specs/V0.1.0.md#summary")

	out, err := runRoot(t, "stats", "--active-spec", "--json")
	if err != nil {
		t.Fatalf("stats --active-spec --json: %v (output %q)", err, out)
	}
	var report struct {
		statsJSON
		Scope struct {
			Kind                       string `json:"kind"`
			ActiveSpecPath             string `json:"active_spec_path"`
			SubjectTaskCount           int    `json:"subject_task_count"`
			ExcludedTaskCount          int    `json:"excluded_task_count"`
			DependencyContextTaskCount int    `json:"dependency_context_task_count"`
			MalformedSubjectCount      int    `json:"malformed_subject_spec_ref_count"`
			MalformedLedgerCount       int    `json:"malformed_ledger_spec_ref_count"`
			SpecRefIssues              []struct {
				TaskID         string `json:"task_id"`
				SpecRef        string `json:"spec_ref"`
				Classification string `json:"classification"`
			} `json:"spec_ref_issues"`
		} `json:"scope"`
	}
	decodeMachineResult(t, out, &report)
	if report.TotalTasks != 2 {
		t.Errorf("scoped total = %d, want 2", report.TotalTasks)
	}
	if todo, _ := statusCountPercent(t, report.statsJSON, "todo"); todo != 1 {
		t.Errorf("scoped todo = %d, want 1", todo)
	}
	if report.Dependencies.LongestChain != 2 {
		t.Errorf("scoped longest chain = %d, want 2", report.Dependencies.LongestChain)
	}
	if report.Scope.Kind != "active_spec" || report.Scope.ActiveSpecPath != "specs/v0.1.0.md" {
		t.Errorf("scope = %+v, want active v0.1.0", report.Scope)
	}
	if report.Scope.SubjectTaskCount != 2 || report.Scope.ExcludedTaskCount != 4 || report.Scope.DependencyContextTaskCount != 1 {
		t.Errorf("scope counts = %+v, want subjects/excluded/context 2/4/1", report.Scope)
	}
	if report.Scope.MalformedSubjectCount != 1 || report.Scope.MalformedLedgerCount != 3 {
		t.Errorf("malformed counts = %+v, want 1/3", report.Scope)
	}
	if len(report.Scope.SpecRefIssues) != 3 || report.Scope.SpecRefIssues[0].TaskID != "T-4" || report.Scope.SpecRefIssues[0].SpecRef != "specs/v0.1.0.md#missing" || report.Scope.SpecRefIssues[0].Classification != "active_path_invalid_anchor" || report.Scope.SpecRefIssues[1].TaskID != "T-5" || report.Scope.SpecRefIssues[1].SpecRef != "malformed" || report.Scope.SpecRefIssues[1].Classification != "unclassifiable" || report.Scope.SpecRefIssues[2].TaskID != "T-6" || report.Scope.SpecRefIssues[2].SpecRef != "specs/V0.1.0.md#summary" || report.Scope.SpecRefIssues[2].Classification != "unclassifiable" {
		t.Errorf("scope issues = %+v, want ordered active-path and unclassifiable issues", report.Scope.SpecRefIssues)
	}
}

func TestStatsDefaultJSONRemainsUnscoped(t *testing.T) {
	root := setupRepo(t)
	writeStatsTask(t, root, "T-1", "todo", "specs/v0.1.0.md#summary")

	out, err := runRoot(t, "stats", "--json")
	if err != nil {
		t.Fatalf("stats --json: %v (output %q)", err, out)
	}
	if !strings.Contains(out, `"scope": null`) {
		t.Errorf("default stats payload does not say that it is unscoped: %q", out)
	}
}

func TestStatsActiveSpecGraphIncludesContextAndMissingNodes(t *testing.T) {
	root := setupRepo(t)
	if err := os.WriteFile(filepath.Join(root, "specs", "v0.2.0.md"), []byte("# Other\n\n## Summary\n"), 0o644); err != nil {
		t.Fatalf("write old spec: %v", err)
	}
	writeStatsTask(t, root, "T-1", "todo", "specs/v0.1.0.md#summary", "T-2", "T-missing")
	writeStatsTask(t, root, "T-2", "completed", "specs/v0.2.0.md#summary")

	out, err := runRoot(t, "stats", "--active-spec", "--format", "dot")
	if err != nil {
		t.Fatalf("stats --active-spec --format dot: %v (output %q)", err, out)
	}
	for _, want := range []string{`"T-2" [label="T-2\nTask T-2\n(completed)\n[off-spec context]"`, `"missing:T-missing"`, `"T-1" -> "missing:T-missing"`} {
		if !strings.Contains(out, want) {
			t.Errorf("scoped graph missing %q:\n%s", want, out)
		}
	}
}

func TestValidateRejectsNonCanonicalOrIncoherentActiveSpec(t *testing.T) {
	root := setupRepo(t)
	statePath := filepath.Join(root, "planning", "STATE.md")
	original, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	for _, replacement := range []string{
		"specs/../specs/v0.1.0.md",
		"specs/V0.1.0.md",
		"specs/v0.2.0.md",
	} {
		updated := strings.Replace(string(original), "specs/v0.1.0.md", replacement, 1)
		if err := os.WriteFile(statePath, []byte(updated), 0o644); err != nil {
			t.Fatalf("write state: %v", err)
		}
		if out, err := runRoot(t, "validate"); err == nil {
			t.Errorf("validate accepted active path %q: %q", replacement, out)
		}
	}
}

func TestValidateRejectsSymlinkedActiveSpec(t *testing.T) {
	root := setupRepo(t)
	specPath := filepath.Join(root, "specs", "v0.1.0.md")
	targetPath := filepath.Join(root, "specs", "actual-v0.1.0.md")
	if err := os.Rename(specPath, targetPath); err != nil {
		t.Fatalf("move active spec: %v", err)
	}
	if err := os.Symlink(filepath.Base(targetPath), specPath); err != nil {
		t.Skipf("create active-spec symlink: %v", err)
	}

	if out, err := runRoot(t, "validate"); err == nil {
		t.Errorf("validate accepted symlinked active spec: %q", out)
	}
}
