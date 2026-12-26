package taskrail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/tessariq/taskrail/internal/durabletx"
)

// resultContract runs the real CLI and checks every document it prints against
// the companion's shapes and the command registry.
type resultContract struct {
	binary string
	shapes contractChecker
	seen   map[string]bool // command and result shape
}

func newResultContract(t *testing.T) *resultContract {
	t.Helper()
	binary, err := skillEvalBuiltBinary(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return &resultContract{binary: binary, shapes: companionShapes(t), seen: map[string]bool{}}
}

// run returns the result of a command that must have one.
func (c *resultContract) run(t *testing.T, repo string, args ...string) json.RawMessage {
	t.Helper()
	result, code := c.invoke(t, repo, args...)
	if code != "" {
		t.Errorf("%v: %s: %s", args, code, result)
	}
	return result
}

// refuse returns the error details of a command that must fail with code.
func (c *resultContract) refuse(t *testing.T, repo, code string, args ...string) json.RawMessage {
	t.Helper()
	details, got := c.invoke(t, repo, args...)
	if got != code {
		t.Errorf("%v: code %q, want %q: %s", args, got, code, details)
	}
	return details
}

// invoke returns the result, or the error details and their code.
func (c *resultContract) invoke(t *testing.T, repo string, args ...string) (json.RawMessage, string) {
	t.Helper()
	command := exec.CommandContext(context.Background(), c.binary, append(slices.Clone(args), "--json")...)
	command.Dir = repo
	stdout, runErr := command.Output()
	var exit *exec.ExitError
	if runErr != nil && !errors.As(runErr, &exit) {
		t.Fatal(runErr)
	}
	var envelope struct {
		Command string
		Result  json.RawMessage
		Error   *struct {
			Code    string
			Details json.RawMessage
		}
	}
	if err := json.Unmarshal(stdout, &envelope); err != nil {
		t.Fatalf("%v: %v\n%s", args, err, stdout)
	}
	entry, ok := MachineCommandEntryFor(envelope.Command, MachineSurfaceStdout)
	if !ok || !strings.HasPrefix(strings.Join(args, " "), envelope.Command) {
		t.Fatalf("%v names the command %q", args, envelope.Command)
	}
	if envelope.Error != nil {
		if exit == nil || !slices.Contains(entry.Errors, envelope.Error.Code) {
			t.Errorf("%v: exit error %v with code %s", args, runErr, envelope.Error.Code)
		}
		if err := c.shapes.check("$", contractType{{token: "ErrorEnvelope"}}, stdout); err != nil {
			t.Errorf("%v:\n%v", args, err)
		}
		return envelope.Error.Details, envelope.Error.Code
	}
	if exit != nil && entry.NonzeroResult == "never" {
		t.Errorf("%v: a result exits non-zero: %v", args, runErr)
	}
	var failures []error
	for _, shape := range entry.Results {
		c.shapes.acceptResults(shape)
		err := c.shapes.check("$", contractType{{token: "SuccessEnvelope"}}, stdout)
		if err == nil {
			c.seen[envelope.Command+" "+shape] = true
			return envelope.Result, ""
		}
		failures = append(failures, fmt.Errorf("not %s:\n%w", shape, err))
	}
	t.Errorf("%v: %v", args, errors.Join(failures...))
	return envelope.Result, ""
}

// reports runs every read-only report. Only a broken repository may refuse one,
// except that local commands need local storage.
func (c *resultContract) reports(t *testing.T, repo string, mode StorageMode, broken bool) {
	t.Helper()
	for _, args := range [][]string{
		{"validate"}, {"status"}, {"stats"}, {"stats", "--active-spec"}, {"coverage"}, {"coverage", "--gaps"},
		{"repair"}, {"task", "loop", "list"}, {"loop", "--dry-run"}, {"spec", "list"},
		{"spec", "show", "v0.5.0"}, {"spec", "show", "v0.5.0", "--anchors"}, {"prompt", "list"}, {"lock", "status"},
		{"local", "status"}, {"local", "path"},
	} {
		details, code := c.invoke(t, repo, args...)
		if code != "" && !broken && (args[0] != "local" || mode == StorageLocal) {
			t.Errorf("%v: %s: %s", args, code, details)
		}
	}
}

func digestFile(t *testing.T, path string) string {
	t.Helper()
	return digestRaw([]byte(readFileString(t, path)))
}

// The shapes, codes, and assignment come from the companion. Each repository
// serves many commands, because a process per command is the main cost (T-505).
func TestEveryJSONResultMatchesTheContract(t *testing.T) {
	clearLoopChildEnvironment(t)
	for _, mode := range []StorageMode{StorageCommitted, StorageLocal} {
		t.Run(string(mode), func(t *testing.T) {
			contract := newResultContract(t)
			contract.initialize(t, mode)
			svc, git := workflowPublicationFixture(t, mode)
			repo, root := svc.paths.RepoRoot, svc.paths.StorageRoot
			contract.reports(t, repo, mode, false)
			contract.run(t, repo, "next")
			git("add", ".")
			git("commit", "-q", "--allow-empty", "-m", "next")
			contract.publish(t, svc)
			contract.author(t, repo, root)
			git("add", ".")
			git("commit", "-q", "--allow-empty", "-m", "populated")
			contract.reports(t, repo, mode, false)
			var preview LoopDryRunResult
			if err := json.Unmarshal(contract.run(t, repo, "loop", "--dry-run"), &preview); err != nil {
				t.Fatal(err)
			}
			if preview.Delivery == nil || preview.Delivery.TaskrailMetadataCommitRequired != (mode == StorageCommitted) {
				t.Errorf("loop --dry-run delivery = %+v", preview.Delivery)
			}
			if mode == StorageLocal {
				contract.run(t, repo, "local", "promote")
			}
			contract.recover(t, svc)
			contract.invalidate(t, repo, root, mode)

			for _, entry := range MachineCommandInventory() {
				localOnly := strings.HasPrefix(entry.Command, "local ")
				if entry.Surface != MachineSurfaceStdout || localOnly && mode == StorageCommitted {
					continue
				}
				for _, shape := range entry.Results {
					if !contract.seen[entry.Command+" "+shape] {
						t.Errorf("no invocation of %s returned %s", entry.Command, shape)
					}
				}
			}
		})
	}
}

func (c *resultContract) initialize(t *testing.T, mode StorageMode) {
	t.Helper()
	repo := realGitRepo(t)
	writeFile(t, filepath.Join(repo, "notes.md"), "# Notes\n\n## Empty\n\n## Task\n\nBody.\n\n- Item\n")
	c.run(t, repo, "retrofit", "notes.md")
	c.run(t, repo, "retrofit")
	c.run(t, repo, "retrofit", "notes.md", "--emit-prompt")
	args := []string{"init", "--with-skills"}
	if mode == StorageLocal {
		args = append(args, "--local")
	}
	c.run(t, repo, args...)
	c.run(t, repo, "init")
	retrofit := realGitRepo(t)
	writeFile(t, filepath.Join(retrofit, "docs", "plan.md"), "# Plan\n")
	c.run(t, retrofit, "retrofit", "--apply")
}

// author runs every command that changes specs and tasks.
func (c *resultContract) author(t *testing.T, repo, root string) {
	t.Helper()
	writeFile(t, filepath.Join(repo, "notes.md"), "# Notes\n\n## Empty\n\n## Task\n\nBody.\n\n- Item\n")
	for _, target := range []string{"tasks", "spec", "planning"} {
		c.run(t, repo, "import", "notes.md", "--to", target)
	}
	c.run(t, repo, "import", "notes.md", "--to", "tasks", "--emit-prompt")
	c.run(t, repo, "spec", "add", "v0.6.0")
	// Punctuation alone gives a heading no slug.
	second := filepath.Join(root, "specs", "v0.6.0.md")
	writeFile(t, second, readFileString(t, second)+"\n## Potential Features\n\n### Area\n\n### ...\n")
	c.run(t, repo, "spec", "diff", "v0.5.0", "v0.6.0")
	c.run(t, repo, "spec", "diff", "v0.5.0", "v0.5.0")
	c.run(t, repo, "spec", "activate", "v0.6.0")
	c.run(t, repo, "spec", "activate", "v0.5.0")

	const ref = "specs/v0.5.0.md#first-area"
	for _, draft := range []string{
		`{"schema_version":1,"target":"tasks","tasks":[{"key":"one","title":"First","spec_ref":"` + ref + `"},{"title":"Second","spec_ref":"` + ref + `"}]}`,
		`{"schema_version":1,"target":"spec","source":"notes.md","spec_sections":[{"heading":"Imported"}]}`,
	} {
		writeFile(t, filepath.Join(repo, "draft.json"), draft)
		if result := c.run(t, repo, "import", "--apply", "draft.json"); !strings.Contains(string(result), `"coverage_percent"`) {
			t.Errorf("import --apply reports no coverage: %s", result)
		}
	}
	writeFile(t, filepath.Join(repo, "draft.json"), `{"schema_version":1,"target":"tasks","tasks":[{"title":""}]}`)
	refused := c.refuse(t, repo, "invalid_proposal", "import", "--apply", "draft.json")
	requireViolations(t, "import --apply", refused, "invalid_proposal ")
	create := func(title string) (id string) {
		var created struct {
			TaskID string `json:"task_id"`
		}
		if err := json.Unmarshal(c.run(t, repo, "task", "new", "--title", title, "--spec-ref", ref), &created); err != nil {
			t.Fatal(err)
		}
		return created.TaskID
	}
	dependency, original := create(""), create("Third")
	id := strings.Replace(original, "third", "renamed", 1)
	c.run(t, repo, "task", "show", original)
	task := filepath.Join(root, "planning", "tasks", id+".md")
	writeFile(t, filepath.Join(repo, "body.md"), "## Description\n\nOne outcome.\n\n## Acceptance\n\n- Works.\n\n## Verification Notes\n\n- Test.\n")
	for _, dryRun := range [][]string{{"--dry-run"}, nil} {
		c.run(t, repo, append([]string{"task", "rename", original, "--slug", "renamed"}, dryRun...)...)
	}
	for _, dryRun := range [][]string{{"--dry-run"}, nil} {
		for _, args := range [][]string{
			{"task", "repoint", id, "--spec-ref", "specs/v0.6.0.md#summary"},
			{"task", "author", id, "--body", "body.md", "--expect-sha256", ""},
			{"task", "dependency", "add", id, dependency},
			{"task", "loop", "allow", id, "--reason", "ready"},
			{"task", "loop", "clear", id},
			{"task", "loop", "hold", id, "--reason", "later"},
		} {
			if args[1] == "author" {
				args[len(args)-1] = digestFile(t, task)
			}
			c.run(t, repo, append(args, dryRun...)...)
		}
	}
	c.run(t, repo, "task", "repoint", id, "--spec-ref", ref)
	c.run(t, repo, "task", "author", id, "--body", "body.md", "--expect-sha256", digestFile(t, task))
	c.run(t, repo, "task", "dependency", "remove", id, dependency, "--dry-run")
	c.run(t, repo, "task", "dependency", "remove", id, dependency)
	c.run(t, repo, "start", id)
	c.run(t, repo, "task", "release", id, "--reason", "rework", "--dry-run")
	c.run(t, repo, "task", "release", id, "--reason", "rework")
	c.run(t, repo, "block", id, "--reason", "waiting")
	c.run(t, repo, "status")
	c.run(t, repo, "unblock", id)
	c.run(t, repo, "start", id)
	c.run(t, repo, "verify", id, "--result", "fail", "--summary", "Broken", "--create-followup", "--followup-title", "Follow up")
	c.run(t, repo, "complete", id)
	c.run(t, repo, "verify", id, "--result", "pass", "--summary", "Works")
	c.run(t, repo, "next")
	c.run(t, repo, "start", dependency)
	c.run(t, repo, "next")
	c.run(t, repo, "status")
	c.run(t, repo, "block", dependency, "--reason", "waiting")
	c.run(t, repo, "status")
	if result := c.run(t, repo, "coverage", "--gaps"); !strings.Contains(string(result), `"`+dependency+`"`) {
		t.Errorf("coverage --gaps names no blocked task: %s", result)
	}
	c.run(t, repo, "unblock", dependency)
	c.run(t, repo, "task", "loop", "allow", dependency, "--reason", "ready")
	c.run(t, repo, "prompt", "show", "task-review")
	c.run(t, repo, "prompt", "render", "task-implementation", "--task", dependency)
}

// publish runs the review commands and the import of a published decomposition.
func (c *resultContract) publish(t *testing.T, svc *Service) {
	t.Helper()
	repo := svc.paths.RepoRoot
	review := stageWorkflowReview(t, svc, "workflow-1")
	args := []string{
		"review", "publish", "--type", "workflow", "--proposal", review.Proposal, "--destination", review.Destination,
		"--memory", review.Memory, "--spec", review.Spec, "--expect-spec-sha256", review.ExpectSpecSHA256,
		"--expect-head", review.ExpectHead, "--expect-product-sha256", review.ExpectProductSHA256, "--expect-memory-absent",
	}
	c.run(t, repo, append(args, "--dry-run")...)
	c.run(t, repo, args...)
	c.run(t, repo, "review", "show", review.Destination)

	reviewed := seedPublishedDecomposition(t, svc)
	operands := []string{"--expect-sha256", reviewed.ExpectSHA256, "--review-manifest", reviewed.ReviewManifestPath, "--expect-review-sha256", reviewed.ExpectReviewSHA256}
	c.run(t, repo, append([]string{"import", reviewed.DraftPath}, operands...)...)
	c.run(t, repo, append([]string{"import", "--apply", reviewed.DraftPath}, operands...)...)
}

// recover clears one interrupted transaction and its abandoned lock.
func (c *resultContract) recover(t *testing.T, svc *Service) {
	t.Helper()
	repo, locked := svc.paths.RepoRoot, svc.paths.LockRepository()
	members := []recoverMember{{
		kind: durabletx.Managed, reported: "planning/extra.md", path: "planning/extra.md",
		original: []byte("before"), candidate: []byte("after"), present: true, onDisk: []byte("before"),
	}}
	fabricateRetained(t, locked, recoverFixtureID, "import", "prepared", members, "")
	c.run(t, repo, "recover", recoverFixtureID)
	c.refuse(t, repo, "recovery_pending", "status")
	c.run(t, repo, "recover", recoverFixtureID, "--apply")

	owner := lockOwnerFixture(locked.Root, 1<<30, hostName(t))
	owner.StorageMode, owner.StorageRoot = locked.Mode, locked.StorageRoot()
	raw := seedRecoveryLock(t, locked, owner)
	c.run(t, repo, "lock", "status")
	c.run(t, repo, "lock", "clear", owner.LockID, "--expect-sha256", digestRaw(raw))
}

func hostName(t *testing.T) string {
	t.Helper()
	name, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	return name
}

// requireViolations compares the distinct codes and paths, and their order.
func requireViolations(t *testing.T, name string, raw json.RawMessage, want ...string) {
	t.Helper()
	var report struct{ Violations []struct{ Code, Path string } }
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, violation := range report.Violations {
		got = append(got, violation.Code+" "+violation.Path)
	}
	if !slices.Equal(slices.Compact(got), want) {
		t.Errorf("%s violations = %q, want %q", name, got, want)
	}
}

// invalidate damages the repository in every way that has its own violation code.
func (c *resultContract) invalidate(t *testing.T, repo, root string, mode StorageMode) {
	t.Helper()
	const spec, tasks = "specs/v0.5.0.md#first-area", "planning/tasks/"
	planning := filepath.Join(root, "planning")
	state := filepath.Join(planning, "STATE.md")
	valid := readFileString(t, state)
	setState := func(field, value string) string {
		return regexp.MustCompile(`(?m)^`+field+`: .*$`).ReplaceAllString(valid, field+": "+value)
	}

	// This command repairs an empty active spec path.
	writeFile(t, state, setState("active_spec_path", `""`))
	if result := c.run(t, repo, "spec", "activate", "v0.5.0"); !strings.Contains(string(result), `"active_spec_path": "specs/v0.5.0.md"`) {
		t.Errorf("spec activate left the active spec path unrepaired: %s", result)
	}

	writeTask(t, root, "T-900-bad", "", "in_progress", "urgent", "specs/v0.6.0.md#summary", nil)
	writeFile(t, state, setState("current_task", "T-900-bad"))
	c.run(t, repo, "status")
	c.run(t, repo, "next")
	writeTask(t, root, "T-901-one", "One", "in_progress", "low", spec, nil)
	c.run(t, repo, "repair")

	unreadable := filepath.Join(planning, "tasks", "T-902-two.md")
	writeFile(t, unreadable, "broken\n")
	c.reports(t, repo, mode, true)
	requireViolations(t, "unreadable task", c.run(t, repo, "validate"), "task_unreadable "+tasks+"T-902-two.md")
	if details := c.refuse(t, repo, "repository_invalid", "start", "T-900-bad"); !strings.Contains(string(details), `"`+tasks+`T-902-two.md"`) {
		t.Errorf("the refusal does not name the unreadable task: %s", details)
	}

	writeTask(t, root, "T-900-bad", "Bad", "unknown", "urgent", "specs/v0.5.0.md#missing", []string{"T-999-absent"})
	writeTask(t, root, "T-900-twin", "See planning/artifacts/verify/T-1/report.json", "todo", "low", spec, nil)
	writeTask(t, root, "T-901-one", "One", "todo", "low", spec, []string{"T-902-two"})
	writeTask(t, root, "T-902-two", "Two", "todo", "low", spec, []string{"T-901-one"})
	writeFile(t, unreadable, strings.Replace(readFileString(t, unreadable), "status:", "loop_policy: allow\nstatus:", 1))
	writeFile(t, state, strings.Replace(setState("current_task", "T-900-bad"), "schema_version: 2", "schema_version: 1", 1))
	writeFile(t, filepath.Join(planning, "AUTONOMY.tsv"), "")
	if err := os.Remove(filepath.Join(root, "specs", "README.md")); err != nil {
		t.Fatal(err)
	}
	reports, err := filepath.Glob(filepath.Join(planning, "artifacts", "verify", "*", "*", "report.json"))
	if err != nil || len(reports) == 0 {
		t.Fatalf("verification reports = %v, %v", reports, err)
	}
	for _, report := range reports {
		writeFile(t, report, "broken\n")
	}
	verified := tasks + filepath.Base(filepath.Dir(filepath.Dir(reports[0]))) + ".md"
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-q", "--allow-empty", "-m", "invalid")
	c.reports(t, repo, mode, true)
	want := []string{
		"artifact_reference " + tasks + "T-900-twin.md", "dependency_cycle ", "incompatible_layout planning/STATE.md",
		"invalid_status " + tasks + "T-900-bad.md", "not_initialized specs/README.md", "policy_invalid " + tasks + "T-902-two.md",
		"repository_invalid " + tasks + "T-900-bad.md", "spec_ref_invalid " + tasks + "T-900-bad.md", "state_drift planning/STATE.md",
		"task_id_conflict " + tasks + "T-900-twin.md", "task_not_found " + tasks + "T-900-bad.md",
		"unsupported planning/AUTONOMY.tsv", "verification_evidence_invalid " + verified,
	}
	requireViolations(t, "validate", c.run(t, repo, "validate"), want...)
	requireViolations(t, "task loop clear", c.refuse(t, repo, "validation_failed", "task", "loop", "clear", "T-241-first-task"), want[:len(want)-1]...) // does not read reports
	requireViolations(t, "loop --dry-run", c.refuse(t, repo, "validation_failed", "loop", "--dry-run"), want...)
	documented := readSpecFile(t, "docs", "commands.md")
	for _, violation := range append(want, "task_unreadable ") {
		if code, _, _ := strings.Cut(violation, " "); !strings.Contains(documented, "\n| `"+code+"` |") {
			t.Errorf("docs/commands.md does not explain the violation code %s", code)
		}
	}

	writeFile(t, state, "broken\n")
	c.reports(t, repo, mode, true)
}
