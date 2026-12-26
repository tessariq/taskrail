package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/tessariq/taskrail/internal/taskrail"
)

func TestValidateValidRepo(t *testing.T) {
	setupRepo(t)

	stdout, stderr, err := runRootSplit(t, "validate")
	if err != nil || stdout != "state valid\n" || stderr != "" {
		t.Fatalf("validate: %v (stdout %q, stderr %q)", err, stdout, stderr)
	}

	jsonOut, err := runRoot(t, "validate", "--json")
	if err != nil {
		t.Fatalf("validate --json: %v", err)
	}
	if !strings.Contains(jsonOut, `"valid": true`) {
		t.Fatalf("expected valid:true json, got %q", jsonOut)
	}
}

func TestValidateInvalidRepoExitsNonZero(t *testing.T) {
	root := setupRepo(t)
	// The dependency reaches its violation unquoted, so it must not control the
	// terminal or fake a line (T-481).
	writeTask(t, root, "T-100", "bogus", `"T-404\e[2J\nstate valid"`)

	jsonOut, jsonErr, err := runRootSplit(t, "validate", "--json")
	if err == nil || jsonErr != "" {
		t.Fatalf("validate --json: error %v, want one (stderr %q, want none)", err, jsonErr)
	}
	var result taskrail.ValidationResult
	decodeMachineResult(t, jsonOut, &result)
	wantViolations := []string{
		`task T-100 has invalid status "bogus"`,
		"task T-100 depends on missing task T-404\x1b[2J\nstate valid",
	}
	if !slices.Equal(result.Violations.Messages(), wantViolations) {
		t.Fatalf("violations = %q, want %q", result.Violations.Messages(), wantViolations)
	}

	stdout, stderr, err := runRootSplit(t, "validate")
	if err == nil || err.Error() != "state invalid" {
		t.Fatalf("error = %v, want state invalid", err)
	}
	want := "state invalid\n" +
		`  - task T-100 has invalid status "bogus"` + "\n" +
		`  - task T-100 depends on missing task T-404\x1b[2J\nstate valid` + "\n"
	if stdout != want || stderr != "" {
		t.Fatalf("stdout = %q, want %q; stderr = %q, want none", stdout, want, stderr)
	}
}
