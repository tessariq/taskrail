package taskrail

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tessariq/taskrail/internal/durabletx"
)

const workflowMemoryPath = "planning/reviews/workflow-adversarial/INDEX.json"

// workflowPublicationFixture commits a product file and a selected spec, which
// local storage keeps outside Git.
func workflowPublicationFixture(t *testing.T, mode StorageMode) (*Service, func(...string) string) {
	t.Helper()
	repo, runGit := workflowEvidenceGitRepo(t)
	requireRecoveryDirectoryDurability(t, repo)
	writeFile(t, filepath.Join(repo, "product.txt"), "product\n")
	if mode == StorageCommitted {
		seedFixtureTree(t, repo)
		writeFixtureState(t, repo, "v0.5.0", "", "", "idle")
		markCurrentLayout(t, repo)
		writeFile(t, filepath.Join(repo, ".gitignore"), "planning/artifacts/\n")
	} else if _, err := newTestService(t, repo, time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)).Init(InitInput{Local: true}); err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(repo)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(svc.paths.SpecsDir, "v0.5.0.md"), workflowSpecText)
	runGit("add", ".")
	runGit("commit", "-q", "-m", "workflow fixture")
	return svc, runGit
}

// stageWorkflowReview stages one valid report for the current snapshots and the
// published memory, and returns the operands that publish it.
func stageWorkflowReview(t *testing.T, svc *Service, id string) ReviewPublishInput {
	t.Helper()
	artifacts := filepath.ToSlash(relPath(svc.paths.RepoRoot, svc.paths.ArtifactsDir))
	subjects, err := CaptureWorkflowSubjects(WorkflowSnapshotContext{
		RepoRoot: svc.paths.RepoRoot, Storage: svc.paths.Storage,
		SpecPath: "specs/v0.5.0.md", ReviewsRoot: "planning/reviews", ArtifactsDir: artifacts,
	})
	if err != nil {
		t.Fatal(err)
	}
	prior, err := svc.workflowMemory(workflowMemoryPath)
	if err != nil {
		t.Fatal(err)
	}
	input := ReviewPublishInput{
		Type: "workflow", Proposal: artifacts + "/review-proposals/workflow-adversarial/" + id,
		Memory: workflowMemoryPath, Destination: "planning/reviews/workflow-adversarial/runs/v0.5.0/" + id + ".json", Spec: "v0.5.0",
		ExpectSpecSHA256: subjects.SpecSHA256, ExpectHead: subjects.TestedHead, ExpectProductSHA256: subjects.ProductSHA256,
		ExpectMemoryAbsent: prior == nil,
	}
	if prior != nil {
		input.ExpectMemorySHA256 = digestRaw(prior)
	}
	report := workflowPublicationReportWithPrior(t, subjects, id, prior)
	writeFile(t, filepath.Join(svc.paths.RepoRoot, filepath.FromSlash(input.Proposal), "report.json"), string(report))
	return input
}

func assertWorkflowRefusal(t *testing.T, svc *Service, input ReviewPublishInput, code string) {
	t.Helper()
	if _, err := svc.ReviewPublish(previewOf(input)); err == nil || MachineFailureFor(err).Code != code {
		t.Fatalf("ReviewPublish error = %v, want code %s", err, code)
	}
}

func TestReviewPublishWorkflowPreviewAndApplyBindReportAndMemory(t *testing.T) {
	for _, mode := range []StorageMode{StorageCommitted, StorageLocal} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()
			svc, runGit := workflowPublicationFixture(t, mode)
			for _, id := range []string{"workflow-1", "workflow-2"} {
				input := stageWorkflowReview(t, svc, id)
				before := snapshotTree(t, svc.paths.RepoRoot)
				preview, err := svc.ReviewPublish(previewOf(input))
				if err != nil {
					t.Fatalf("preview %s: %v", id, err)
				}
				if preview.Applied || len(preview.Files) != 2 || preview.Proposal != input.Proposal || preview.Files[0].Source != input.Proposal+"/report.json" {
					t.Fatalf("preview = %+v", preview)
				}
				if !maps.Equal(before, snapshotTree(t, svc.paths.RepoRoot)) {
					t.Fatal("preview changed the repository")
				}
				assertDirectReviewLockHeld(t, svc, input)
				if _, err := svc.ReviewPublish(input); err != nil {
					t.Fatalf("apply %s: %v", id, err)
				}
				staged := readFileString(t, filepath.Join(svc.paths.RepoRoot, filepath.FromSlash(input.Proposal), "report.json"))
				if got := readFileString(t, filepath.Join(svc.paths.StorageRoot, filepath.FromSlash(input.Destination))); got != staged {
					t.Fatalf("published report = %q, want the staged bytes", got)
				}
				if memory := readFileString(t, filepath.Join(svc.paths.StorageRoot, filepath.FromSlash(workflowMemoryPath))); digestRaw([]byte(memory)) != preview.Files[1].SHA256 {
					t.Fatalf("published memory = %q, want the previewed digest", memory)
				}
				if mode == StorageCommitted {
					runGit("add", ".")
					runGit("commit", "-q", "-m", id)
				}
			}
		})
	}
}

// Local storage has no Git tree that binds the spec, so only the publisher's own
// read of active storage notices an edit (T-504).
func TestReviewPublishWorkflowRefusesDriftAndForeignProposals(t *testing.T) {
	svc, runGit := workflowPublicationFixture(t, StorageLocal)
	input := stageWorkflowReview(t, svc, "workflow-1")
	if _, err := svc.ReviewPublish(previewOf(input)); err != nil {
		t.Fatalf("control preview: %v", err)
	}

	spec := filepath.Join(svc.paths.SpecsDir, "v0.5.0.md")
	writeFile(t, spec, workflowSpecText+"edited\n")
	assertWorkflowRefusal(t, svc, input, MachineCodeSourceChanged)
	writeFile(t, spec, workflowSpecText)

	stale := input
	stale.ExpectHead = strings.Repeat("0", 40)
	assertWorkflowRefusal(t, svc, stale, MachineCodeSourceChanged)
	stale = input
	stale.ExpectProductSHA256 = reviewDigestA
	assertWorkflowRefusal(t, svc, stale, MachineCodeSourceChanged)

	// The apply reads its subjects again under the lock. A change after that read
	// must still refuse before anything is published (T-504).
	head := strings.TrimSpace(runGit("rev-parse", "HEAD"))
	memory := filepath.Join(svc.paths.StorageRoot, filepath.FromSlash(workflowMemoryPath))
	destination := filepath.Join(svc.paths.StorageRoot, filepath.FromSlash(input.Destination))
	removeForeign := func(file string) {
		if got := readFileString(t, file); got != "foreign\n" {
			t.Fatalf("publication replaced a late %s with %q", file, got)
		}
		if err := os.RemoveAll(filepath.Join(svc.paths.PlanningDir, "reviews")); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshotTree(t, svc.paths.StorageRoot)
	t.Cleanup(func() { testHookAfterWorkflowObservation = nil })
	for _, late := range []struct {
		name, code   string
		change, undo func()
	}{
		{"spec", MachineCodeSourceChanged, func() { writeFile(t, spec, workflowSpecText+"edited\n") }, func() { writeFile(t, spec, workflowSpecText) }},
		{"HEAD", MachineCodeSourceChanged, func() { runGit("commit", "-q", "--allow-empty", "-m", "moved") }, func() { runGit("reset", "-q", head) }},
		{"memory", MachineCodeSourceChanged, func() { writeFile(t, memory, "foreign\n") }, func() { removeForeign(memory) }},
		{"destination", MachineCodeDestinationExists, func() { writeFile(t, destination, "foreign\n") }, func() { removeForeign(destination) }},
	} {
		reads := 0
		testHookAfterWorkflowObservation = func() {
			if reads++; reads == 2 {
				late.change()
			}
		}
		if _, err := svc.ReviewPublish(input); err == nil || MachineFailureFor(err).Code != late.code {
			t.Fatalf("apply over a late %s change = %v, want %s", late.name, err, late.code)
		}
		late.undo()
		if !maps.Equal(before, snapshotTree(t, svc.paths.StorageRoot)) {
			t.Fatalf("refused apply over a late %s change wrote to local storage", late.name)
		}
	}
	testHookAfterWorkflowObservation = nil

	proposal := filepath.Join(svc.paths.RepoRoot, filepath.FromSlash(input.Proposal))
	writeFile(t, filepath.Join(proposal, "z.json"), "{}")
	assertWorkflowRefusal(t, svc, input, MachineCodeInvalidProposal)
	if err := os.Remove(filepath.Join(proposal, "z.json")); err != nil {
		t.Fatal(err)
	}

	renamed := input
	renamed.Proposal += "-other"
	if err := os.Rename(proposal, proposal+"-other"); err != nil {
		t.Fatal(err)
	}
	assertWorkflowRefusal(t, svc, renamed, MachineCodeInvalidProposal)
}

func TestReviewPublishWorkflowRejectsUnexpectedMemory(t *testing.T) {
	svc, _ := workflowPublicationFixture(t, StorageLocal)
	index := emptyWorkflowIndex()
	prior, err := EncodeWorkflowIndex(index)
	if err != nil {
		t.Fatal(err)
	}
	memory := filepath.Join(svc.paths.StorageRoot, filepath.FromSlash(workflowMemoryPath))
	writeFile(t, memory, string(prior))
	input := stageWorkflowReview(t, svc, "workflow-1")

	absent := input
	absent.ExpectMemoryAbsent, absent.ExpectMemorySHA256 = true, ""
	assertWorkflowRefusal(t, svc, absent, MachineCodeSourceChanged)

	index.NextFindingNumber = 2
	changed, err := EncodeWorkflowIndex(index)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, memory, string(changed))
	assertWorkflowRefusal(t, svc, input, MachineCodeSourceChanged)
}

func TestRecoverWorkflowPublicationRestoresOrAcceptsTheRetainedPair(t *testing.T) {
	for _, test := range []struct {
		name, phase, action string
		mode                StorageMode
	}{
		{"interrupted publish restores", "publishing", "restore_original", StorageCommitted},
		{"validated pair accepts", "candidate_published", "accept_candidate", StorageCommitted},
		{"validated local pair with prior memory accepts", "candidate_published", "accept_candidate", StorageLocal},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			svc, _ := workflowPublicationFixture(t, test.mode)
			var prior []byte
			if test.mode == StorageLocal {
				var err error
				if prior, err = EncodeWorkflowIndex(emptyWorkflowIndex()); err != nil {
					t.Fatal(err)
				}
				writeFile(t, filepath.Join(svc.paths.StorageRoot, filepath.FromSlash(workflowMemoryPath)), string(prior))
			}
			input := stageWorkflowReview(t, svc, "workflow-1")
			candidate, err := svc.workflowReviewPublication(input)
			if err != nil {
				t.Fatal(err)
			}
			fabricateRetained(t, svc.paths.LockRepository(), recoverFixtureID, "review publish", test.phase, []recoverMember{
				{kind: durabletx.Managed, reported: input.Memory, path: input.Memory, original: prior, candidate: candidate.index, fence: []byte(workflowPublicationFence), present: true, onDisk: []byte(workflowPublicationFence)},
				{kind: durabletx.Managed, reported: input.Destination, path: input.Destination, candidate: candidate.report, present: true, onDisk: candidate.report},
			}, "")
			// Later edits must not strand the publication: the fence froze its inputs.
			writeFile(t, filepath.Join(svc.paths.SpecsDir, "v0.5.0.md"), workflowSpecText+"edited\n")

			result, err := newRecoverService(t, svc.paths).RecoverTransaction(context.Background(), recoverFixtureID, true)
			if err != nil {
				t.Fatalf("RecoverTransaction: %v", err)
			}
			if result.Action != test.action || !result.Applied {
				t.Fatalf("result = %+v", result)
			}
			memoryBytes, memoryErr := os.ReadFile(filepath.Join(svc.paths.StorageRoot, filepath.FromSlash(input.Memory)))
			publishedReport, reportErr := os.ReadFile(filepath.Join(svc.paths.StorageRoot, filepath.FromSlash(input.Destination)))
			if test.action == "restore_original" {
				if !os.IsNotExist(memoryErr) || !os.IsNotExist(reportErr) {
					t.Fatalf("restore retained a partial pair: memory=%v report=%v", memoryErr, reportErr)
				}
				return
			}
			if string(memoryBytes) != string(candidate.index) || string(publishedReport) != string(candidate.report) {
				t.Fatalf("accepted pair = memory %q/%v report %q/%v", memoryBytes, memoryErr, publishedReport, reportErr)
			}
		})
	}
}

func workflowPublicationReportWithPrior(t *testing.T, subjects WorkflowSubjects, id string, prior []byte) []byte {
	t.Helper()
	format := func(after string) []byte {
		before := "absent"
		if prior != nil {
			before = digestRaw(prior)
		}
		return []byte(fmt.Sprintf(`{"schema_version":1,"prompt_id":"workflow-adversarial","prompt_contract_version":"v1","prompt_template_sha256":"%s","prompt_source":"builtin","review_id":"%s","spec_path":"%s","spec_sha256":"%s","tested_head":"%s","product_sha256":"%s","context_mode":"fresh","generated_at":"2026-08-12T10:00:00Z","scope":{"summary":"lifecycle probe","surfaces":[{"surface_key":"lifecycle/transitions","angle":"repeat completion","rationale":"first run","outcome":"finding","evidence_refs":[{"review_id":"%s","probe_id":"probe-1","observation_id":"obs-1"}],"finding_ids":["WF-000001"],"next_angle":"retry after fix"}],"freshness_assessments":[]},"probes":[{"probe_id":"probe-1","surface_keys":["lifecycle/transitions"],"action":"repeat completion","executed":true,"outcome":"fail","observation_ids":["obs-1"],"evidence_refs":[{"review_id":"%s","probe_id":"probe-1","observation_id":"obs-1"}] }],"observations":[{"observation_id":"obs-1","probe_id":"probe-1","expected":"one completion","observed":"two completions","outcome":"supports-finding","evidence":[{"kind":"command","summary":"repeat completion succeeded","path":null,"sha256":null,"command":"taskrail complete T-1","exit_code":0}]}],"findings":[{"finding_id":"WF-000001","severity":"high","evidence_refs":[{"review_id":"%s","probe_id":"probe-1","observation_id":"obs-1"}],"impact":"terminal transition repeats","status":"open","rationale":"observed directly"}],"index_sha256_before":"%s","index_sha256_after":"%s"}`,
			builtinPromptDigest(t, "workflow-adversarial"), id, subjects.SpecPath, subjects.SpecSHA256, subjects.TestedHead, subjects.ProductSHA256, id, id, id, before, after))
	}
	report, err := DecodeWorkflowReport(format(reviewDigestA), subjects)
	if err != nil {
		t.Fatal(err)
	}
	index := emptyWorkflowIndex()
	if prior != nil {
		index, err = DecodeWorkflowIndex(prior)
		if err != nil {
			t.Fatal(err)
		}
	}
	candidate, err := buildWorkflowIndexCandidate(index, report)
	if err != nil {
		t.Fatal(err)
	}
	return format(candidate.SHA256)
}
