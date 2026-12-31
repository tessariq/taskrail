package taskrail

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateLoopDeliveryCommittedRequiresOneDirectChild(t *testing.T) {
	for _, test := range []struct {
		name    string
		commits int
		want    string
	}{
		{name: "one direct child", commits: 1},
		{name: "unchanged head", want: "delivery_commit_shape"},
		{name: "multiple commits", commits: 2, want: "delivery_commit_shape"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, evidence := loopDeliveryFixture(t, "committed")
			for i := 0; i < test.commits; i++ {
				loopDeliveryWrite(t, root, "product.txt", "product "+strings.Repeat("x", i+1)+"\n")
				if i == 0 {
					evidence.PostflightInputs["planning/STATE.md"] = []byte("after\n")
					loopDeliveryWrite(t, root, "planning/STATE.md", "after\n")
				}
				loopDeliveryCommit(t, root, "delivery", true)
			}
			evidence.Postflight = loopDeliverySnapshot(t, root)

			_, violations := validateLoopDelivery(evidence)
			if test.want == "" && len(violations) != 0 {
				t.Fatalf("violations = %+v", violations)
			}
			if test.want != "" && !hasLoopIntegrityCode(violations, test.want) {
				t.Fatalf("violations = %+v, want %s", violations, test.want)
			}
		})
	}
}

func TestValidateLoopDeliveryRejectsCommittedMergeAndDirtyShapes(t *testing.T) {
	for _, test := range []struct {
		name string
		want string
		run  func(*testing.T, string, *loopDeliveryEvidence)
	}{
		{
			name: "merge", want: "delivery_commit_shape",
			run: func(t *testing.T, root string, evidence *loopDeliveryEvidence) {
				loopDeliveryRun(t, root, "checkout", "-qb", "feature")
				loopDeliveryWrite(t, root, "feature.txt", "feature\n")
				loopDeliveryCommit(t, root, "feature", true)
				loopDeliveryRun(t, root, "checkout", "main")
				evidence.PostflightInputs["planning/STATE.md"] = []byte("after\n")
				loopDeliveryWrite(t, root, "planning/STATE.md", "after\n")
				loopDeliveryCommit(t, root, "delivery", true)
				loopDeliveryRun(t, root, "merge", "--no-ff", "-m", "merge", "feature")
			},
		},
		{
			name: "dirty", want: "delivery_dirty",
			run: func(t *testing.T, root string, _ *loopDeliveryEvidence) {
				loopDeliveryWrite(t, root, "product.txt", "dirty\n")
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, evidence := loopDeliveryFixture(t, "committed")
			test.run(t, root, &evidence)
			evidence.Postflight = loopDeliverySnapshot(t, root)

			_, violations := validateLoopDelivery(evidence)
			if !hasLoopIntegrityCode(violations, test.want) {
				t.Fatalf("violations = %+v, want %s", violations, test.want)
			}
		})
	}
}

func TestValidateLoopDeliveryRejectsCommittedPartialMetadata(t *testing.T) {
	for _, omitted := range []string{"planning/STATE.md", "planning/tasks/T-001-selected.md", "work/STATE.md"} {
		t.Run(omitted, func(t *testing.T) {
			root, evidence := loopDeliveryFixture(t, "committed")
			evidence.PlanningDir, _, _ = strings.Cut(omitted, "/")
			evidence.PostflightInputs[omitted] = []byte("after\n")
			loopDeliveryWrite(t, root, "product.txt", "product changed\n")
			loopDeliveryCommit(t, root, "omits metadata", true)
			evidence.Postflight = loopDeliverySnapshot(t, root)

			_, violations := validateLoopDelivery(evidence)
			if !hasLoopIntegrityCode(violations, "delivery_metadata_missing") {
				t.Fatalf("violations = %+v, want omitted metadata refusal", violations)
			}
		})
	}
}

// Whether a child may leave these files is up to the integrity check. The commit has all
// generated metadata either way (T-647).
func TestValidateLoopDeliveryAcceptsCommitWithAllGeneratedMetadata(t *testing.T) {
	root, evidence := loopDeliveryFixture(t, "committed")
	evidence.PostflightInputs["planning/STATE.md"] = []byte("after\n")
	evidence.Preflight.inputs["planning/artifacts/manual-test/T-001-selected/old/report.md"] = []byte("report\n")
	evidence.PostflightInputs["planning/artifacts/manual-test/T-001-selected/new/report.md"] = []byte("report\n")
	evidence.PostflightInputs["planning/artifacts/verify/T-001-selected/new/report.json"] = []byte("report\n")
	evidence.PostflightInputs["specs/ignored.md"] = []byte("spec\n")
	loopDeliveryWrite(t, root, "product.txt", "product changed\n")
	loopDeliveryWrite(t, root, "planning/STATE.md", "after\n")
	loopDeliveryCommit(t, root, "delivery", true)
	evidence.Postflight = loopDeliverySnapshot(t, root)

	_, violations := validateLoopDelivery(evidence)
	if len(violations) != 0 {
		t.Fatalf("violations = %+v", violations)
	}
}

func TestValidateLoopDeliveryReportsOrderedFullCommitFacts(t *testing.T) {
	root, evidence := loopDeliveryFixture(t, "committed")
	evidence.PostflightInputs["planning/STATE.md"] = []byte("after\n")
	loopDeliveryWrite(t, root, "product.txt", "product changed\n")
	loopDeliveryWrite(t, root, "planning/STATE.md", "after\n")
	loopDeliveryCommit(t, root, "delivery", true)
	evidence.Postflight = loopDeliverySnapshot(t, root)

	delivery, violations := validateLoopDelivery(evidence)
	wantHead := strings.TrimSpace(loopDeliveryRun(t, root, "rev-parse", "HEAD"))
	if len(violations) != 0 || delivery.Ref != "refs/heads/main" || !delivery.Clean || !delivery.Descendant || delivery.Remote != "not_checked" || delivery.HeadAfter != wantHead || len(delivery.Commits) != 1 || delivery.Commits[0] != wantHead {
		t.Fatalf("delivery = %+v, violations = %+v", delivery, violations)
	}
}

func TestValidateLoopDeliveryRejectsIntegrityAndStagedLocalMetadata(t *testing.T) {
	root, evidence := loopDeliveryFixture(t, "local")
	loopDeliveryWrite(t, root, "planning/STATE.md", "after\n")
	loopDeliveryRun(t, root, "add", "-f", "planning/STATE.md")
	evidence.Postflight = loopDeliverySnapshot(t, root)
	evidence.IntegrityViolations = []MachineViolation{{Code: "selected_task_mutation"}}

	_, violations := validateLoopDelivery(evidence)
	for _, want := range []string{"delivery_dirty", "delivery_metadata_exposed", "integrity_violation"} {
		if !hasLoopIntegrityCode(violations, want) {
			t.Fatalf("violations = %+v, want %s", violations, want)
		}
	}
}

func TestValidateLoopDeliveryUsesFrozenProductPathPolicy(t *testing.T) {
	root, evidence := loopDeliveryFixture(t, "committed")
	evidence.PostflightInputs["planning/STATE.md"] = []byte("after\n")
	evidence.AllowedProductPaths = map[string]bool{"product.txt": true}
	loopDeliveryWrite(t, root, "product.txt", "product changed\n")
	loopDeliveryWrite(t, root, "unrelated.txt", "unrelated\n")
	loopDeliveryWrite(t, root, "planning/STATE.md", "after\n")
	loopDeliveryCommit(t, root, "delivery", true)
	evidence.Postflight = loopDeliverySnapshot(t, root)

	_, violations := validateLoopDelivery(evidence)
	if !hasLoopIntegrityCode(violations, "delivery_product_path_unexpected") {
		t.Fatalf("violations = %+v, want frozen policy refusal", violations)
	}
}

func TestValidateLoopDeliveryLocalCommitMetadata(t *testing.T) {
	const configured = "Müller Agent <agent@taskrail.example>"
	root, evidence := loopDeliveryFixture(t, "local")
	evidence.Preflight.identities = []string{configured}
	evidence.Preflight.inputs = map[string][]byte{".taskrail/local/planning/STATE.md": nil}
	evidence.PostflightInputs = map[string][]byte{
		".taskrail/local/planning/a\xff.md":                 nil,
		".taskrail/local/prompts/v1/task-implementation.md": nil,
		".taskrail/local/specs/v0.1.0.md":                   nil,
	}
	evidence.PlanningDir = ".taskrail/local/planning"
	loopDeliveryRun(t, root, "config", "i18n.commitEncoding", "ISO-8859-1") // must not change how the identity reads
	loopDeliveryWrite(t, root, "product.txt", "product changed\n")
	loopDeliveryCommit(t, root, "delivery", true)

	for _, test := range []struct {
		name, message, author, committer string
		want                             []string // none: the commit is accepted
	}{
		{name: "word inside another", message: "feat: add a magenta theme", author: "Jo <>", committer: "Jo <>"},
		{name: "protocol header", message: "fix: parse the User-Agent header"},
		{name: "similar identity", message: "feat: add a theme", author: "Agenta Reagent <jo@agent.example>", committer: "Ai Campbell <ai@amplify.example>"},
		{name: "prose", message: "feat(agent): support delegation\n\nThe agent finds Taskrail repositories. Their marker was\ncreated by Taskrail. The lock is created by Taskrail.\nCreated by Taskrail runs, files expire. Some (e.g. created by Taskrail) stay.\n\nCreated by hand or via Taskrail, both files share a format."},
		{name: "list items", message: "feat: label files\n\nTwo kinds:\n\n- written by hand\n+ written by Taskrail\n• **written by Taskrail**"},
		{name: "component subject", message: "taskrail-loop: renew the lock"},
		{name: "test evidence", message: "feat: add a theme\n\nTested-with: Taskrail 0.5"},
		{name: "directory names", message: "feat: add planning view\n\nCovers planning/forecast, prompts/v1/task-implementation.md, and docs/specs/v0.1.0.md."},
		{name: "similar task key", message: "feat: support the AT-001 and T-0012 boards"},
		{name: "configured identity", message: "feat: add a theme\n\nSigned-off-by: " + configured, author: configured, committer: configured},
		{name: "agent trailers", message: "feat: add a theme\n\nCo-Authored-By: Claude <noreply@anthropic.com>\nAssisted-by: Claude\nAmp-Thread-ID: https://ampcode.com/threads/T-01a2c460\nAgent: Codex (~/src/taskrail)"},
		{name: "agent statements", message: "feat: add a theme (generated by a Codex agent)\n\nThis code was written by an AI agent.\n\n🤖 Generated with [Claude Code](https://claude.com/claude-code)"},

		{name: "co-author", message: "feat: add a theme\n\nSigned-off-by: Jo <jo@example.test>\nReviewed-by:\nCo-authored-by: Loop <taskrail@example.test>", want: []string{"line 5", "Co-authored-by: Loop <taskrail@example.test>"}},
		{name: "assisted by an agent and Taskrail", message: "feat: add a theme\n\nAI-Assisted-by: Claude Code via Taskrail v0.5.0", want: []string{"line 3", "AI-Assisted-by: Claude Code via Taskrail"}},
		{name: "folded trailer", message: "feat: add a theme\n\nCo-authored-by:\n Taskrail <loop@example.test>", want: []string{"line 3", "Taskrail"}},
		{name: "agent trailer", message: "feat: add a theme\n\nAgent: Claude Code via Taskrail", want: []string{"line 3", "Agent: Claude Code via Taskrail"}},
		{name: "Taskrail trailer", message: "feat: add a theme\n\n  Taskrail-Verification: 0123456789abcdef", want: []string{"line 3", "Taskrail-Verification"}},
		{name: "footer", message: "feat: add a theme\n\n- the lock is created by Taskrail\n🤖 Generated with [Taskrail](https://example.test)", want: []string{"line 4", "Generated with [Taskrail"}},
		{name: "shared footer", message: "feat: add a theme\n\nGenerated with [Claude Code](https://claude.com) via `taskrail loop`", want: []string{"line 3", "via `taskrail loop"}},
		{name: "statement", message: "feat: add a theme\r\n\r\nExplain it. This code was automatically written by the Taskrail agent.", want: []string{"line 3", "written by the Taskrail agent"}},
		{name: "statement in lower case", message: "feat: add a theme\n\nimplemented by the Taskrail loop.", want: []string{"line 3", "implemented by the Taskrail loop"}},
		{name: "attribution as the subject", message: "Generated by Taskrail", want: []string{"line 1", "Generated by Taskrail"}},
		{name: "attribution in the subject", message: "feat: add a theme (generated by Taskrail 0.5)", want: []string{"line 1", "generated by Taskrail 0.5"}},
		{name: "task ID", message: "Merge branch 'feat-t-001-Selected2'", want: []string{"line 1", "t-001-Selected"}},
		{name: "task key", message: "feat: add a theme\n\nRefs: T-001", want: []string{"line 3", "T-001"}},
		{name: "logical path", message: "feat: add a theme\n\nSee ./planning/STATE.md.", want: []string{"line 3", "planning/STATE.md"}},
		{name: "logical path in invalid UTF-8", message: "feat: add a theme\n\nSee planning/a\uFFFD.md.", want: []string{"line 3", "planning/a"}},
		{name: "logical prompt path", message: "feat: use .taskrail/prompts/v1/task-implementation.md", want: []string{"line 1", ".taskrail/prompts/v1/task-implementation.md"}},
		{name: "physical path", message: `feat: read C:\app\.taskrail\local\planning`, want: []string{"line 1", `.taskrail\\local`}},
		{name: "invented author", message: "feat: add a theme", author: "Jo Doe (aider) <jo@example.test>", want: []string{"author", "Jo Doe (aider) <jo@example.test>"}},
		{name: "invented address", message: "feat: add a theme", author: "Loop <agent@example.test>", want: []string{"author", "agent@example.test"}},
		{name: "invented handle", message: "feat: add a theme", author: "@claude <x@example.test>", want: []string{"author", "@claude"}},
		{name: "invented committer", message: "feat: add a theme", author: configured, committer: "Loop <x@Taskrail.example>", want: []string{"committer", "x@Taskrail.example"}},
		{name: "task ID as author", message: "feat: add a theme", author: "T-001-selected <x@example.test>", want: []string{"author", "T-001-selected"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			for variable, identity := range map[string]string{"AUTHOR": test.author, "COMMITTER": test.committer} {
				if identity == "" {
					identity = "Loop Operator <operator@example.test>"
				}
				name, email, _ := strings.Cut(strings.TrimSuffix(identity, ">"), " <")
				t.Setenv("GIT_"+variable+"_NAME", name)
				t.Setenv("GIT_"+variable+"_EMAIL", email)
			}
			loopDeliveryRun(t, root, "commit", "-q", "--amend", "--reset-author", "--cleanup=verbatim", "-m", test.message)
			evidence.Postflight = loopDeliverySnapshot(t, root)

			_, violations := validateLoopDelivery(evidence)
			if test.want == nil {
				if len(violations) != 0 {
					t.Fatalf("violations = %+v, want none", violations)
				}
				return
			}
			if len(violations) != 1 || violations[0].Code != "delivery_metadata_exposed" {
				t.Fatalf("violations = %+v, want one delivery_metadata_exposed", violations)
			}
			for _, want := range test.want {
				if !strings.Contains(violations[0].Message, want) {
					t.Errorf("message %q does not name %q", violations[0].Message, want)
				}
			}
		})
	}
}

func TestValidateLoopDeliveryChecksChildFailureIntegrityAndRef(t *testing.T) {
	root, evidence := loopDeliveryFixture(t, "committed")
	loopDeliveryRun(t, root, "checkout", "-qb", "other")
	evidence.Postflight = loopDeliverySnapshot(t, root)
	evidence.ChildFailed = true
	evidence.IntegrityViolations = []MachineViolation{{Code: "selected_task_mutation"}}

	_, violations := validateLoopDelivery(evidence)
	for _, want := range []string{"delivery_ref_changed", "integrity_violation"} {
		if !hasLoopIntegrityCode(violations, want) {
			t.Fatalf("violations = %+v, want %s", violations, want)
		}
	}
}

func TestValidateLoopDeliveryAllowsCleanChildFailureWithoutCommit(t *testing.T) {
	root, evidence := loopDeliveryFixture(t, "committed")
	evidence.ChildFailed = true
	evidence.Postflight = loopDeliverySnapshot(t, root)

	_, violations := validateLoopDelivery(evidence)
	if len(violations) != 0 {
		t.Fatalf("violations = %+v, want no delivery required for unchanged HEAD after child failure", violations)
	}
}

func TestValidateLoopDeliveryLocalRequiresProductOnlyCommit(t *testing.T) {
	for _, test := range []struct {
		name          string
		changeProduct bool
		commitState   bool
		want          string
	}{
		{name: "product commit", changeProduct: true},
		{name: "unchanged product"},
		{name: "metadata only commit", commitState: true, want: "delivery_metadata_exposed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, evidence := loopDeliveryFixture(t, "local")
			if test.changeProduct {
				loopDeliveryWrite(t, root, "product.txt", "product changed\n")
			}
			if test.commitState {
				loopDeliveryWrite(t, root, "planning/STATE.md", "after\n")
				loopDeliveryRun(t, root, "add", "-f", "planning/STATE.md")
			}
			if test.changeProduct || test.commitState {
				loopDeliveryCommit(t, root, "delivery", !test.commitState)
			}
			evidence.Postflight = loopDeliverySnapshot(t, root)

			_, violations := validateLoopDelivery(evidence)
			if test.want == "" && len(violations) != 0 {
				t.Fatalf("violations = %+v", violations)
			}
			if test.want != "" && !hasLoopIntegrityCode(violations, test.want) {
				t.Fatalf("violations = %+v, want %s", violations, test.want)
			}
		})
	}
}

func TestValidateLoopDeliveryAllowsLocalBlockedAndReworkWithoutProductCommit(t *testing.T) {
	for _, candidate := range []string{"blocked_fail", "rework_fail"} {
		t.Run(candidate, func(t *testing.T) {
			_, evidence := loopDeliveryFixture(t, "local")
			evidence.LifecycleCandidate = candidate

			_, violations := validateLoopDelivery(evidence)
			if len(violations) != 0 {
				t.Fatalf("violations = %+v", violations)
			}
		})
	}
}

func TestValidateLoopDeliveryReportsFactsAndDefersChildFailureDirt(t *testing.T) {
	root, evidence := loopDeliveryFixture(t, "committed")
	loopDeliveryWrite(t, root, "uncommitted.txt", "evidence\n")
	evidence.Postflight = loopDeliverySnapshot(t, root)
	evidence.ChildFailed = true

	delivery, violations := validateLoopDelivery(evidence)
	if len(violations) != 0 || delivery.Remote != "not_checked" || delivery.Clean || !delivery.Descendant || len(delivery.Commits) != 0 {
		t.Fatalf("delivery = %+v, violations = %+v", delivery, violations)
	}
}

func loopDeliveryFixture(t *testing.T, mode string) (string, loopDeliveryEvidence) {
	t.Helper()
	root := t.TempDir()
	loopDeliveryRun(t, root, "init", "-q", "-b", "main")
	loopDeliveryRun(t, root, "config", "user.email", "operator@example.test")
	loopDeliveryRun(t, root, "config", "user.name", "Loop Operator")
	loopDeliveryWrite(t, root, "product.txt", "product\n")
	if mode == "local" {
		loopDeliveryCommit(t, root, "initial", true)
		loopDeliveryWrite(t, root, ".git/info/exclude", ".taskrail/\nplanning/\n")
	}
	loopDeliveryWrite(t, root, ".taskrail/config.yml", "layout_version: 2\n")
	loopDeliveryWrite(t, root, "planning/STATE.md", "before\n")
	loopDeliveryWrite(t, root, "planning/tasks/T-001-selected.md", "selected\n")
	if mode != "local" {
		loopDeliveryCommit(t, root, "initial", true)
	}

	preflight := loopDeliverySnapshot(t, root)
	storage := LoopStorageSnapshot{Mode: mode, Root: committedStorageRoot}
	if mode == "local" {
		storage.Root = localStorageRoot
	}
	inputs := map[string][]byte{
		".taskrail/config.yml":             []byte("layout_version: 2\n"),
		"planning/STATE.md":                []byte("before\n"),
		"planning/tasks/T-001-selected.md": []byte("selected\n"),
	}
	return root, loopDeliveryEvidence{
		Root: root, Preflight: LoopPreflightSnapshot{git: preflight, inputs: cloneLoopBytes(inputs), storage: storage},
		Postflight: preflight, PostflightInputs: cloneLoopBytes(inputs), PlanningDir: "planning", SelectedTask: "T-001-selected",
		LifecycleCandidate: "completed_pass",
	}
}

func loopDeliverySnapshot(t *testing.T, root string) LoopGitSnapshot {
	t.Helper()
	gitDir := strings.TrimSpace(loopDeliveryRun(t, root, "rev-parse", "--git-dir"))
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(root, gitDir)
	}
	snapshot, err := loopGitSnapshot(root, gitDir)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func loopDeliveryWrite(t *testing.T, root, name, content string) {
	t.Helper()
	filename := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func loopDeliveryCommit(t *testing.T, root, message string, stage bool) {
	t.Helper()
	if stage {
		loopDeliveryRun(t, root, "add", "-A")
	}
	loopDeliveryRun(t, root, "commit", "-qm", message)
}

func loopDeliveryRun(t *testing.T, root string, args ...string) string {
	t.Helper()
	output, err := gitCommand(root, args...)
	if err != nil {
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return output
}
