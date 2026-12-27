package taskrail

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tessariq/taskrail/internal/durabletx"
)

var reviewedImportStorages = []struct {
	name  string
	setup func(*testing.T) *Service
}{
	{"committed", func(t *testing.T) *Service {
		svc := applyFixture(t)
		markCurrentLayout(t, svc.paths.RepoRoot)
		return newTestService(t, svc.paths.RepoRoot, time.Date(2026, 7, 5, 12, 0, 0, 0, time.UTC))
	}},
	{"local", func(t *testing.T) *Service {
		svc, _ := localWriterFixture(t)
		return svc
	}},
}

const reviewedImportBody = "  ## Description  \r\n\r\nDeliver exact bytes.  \r\n\r\n### Boundary\r\n\r\nKeep CRLF.\r\n\r\n## Acceptance\r\n\r\n- Works.\r\n\r\n## Verification Notes\r\n\r\n- Test it.\r\n\r\n## Implementation Notes\r\n"

// seedPublishedDecomposition stores a complete published session and what it
// binds in the active storage, and returns the operands that name it.
func seedPublishedDecomposition(t *testing.T, svc *Service) ReviewedImportInput {
	t.Helper()
	root := svc.paths.StorageRoot
	requireRecoveryDirectoryDurability(t, svc.paths.RepoRoot)
	files, subjects := decompositionGolden()
	body, err := json.Marshal(reviewedImportBody)
	if err != nil {
		t.Fatal(err)
	}
	replaceDecomposition(files, "draft.json", `"## Description\n\nDeliver one outcome.\n\n## Acceptance\n\n- Works.\n\n## Verification Notes\n\n- Test it."`, string(body))
	refreshDecompositionFinalDigests(files)
	writeTask(t, root, "T-240-implement-the-normative-review-schema-decoders", "Existing dependency", "completed", "medium", "specs/v0.1.0.md#summary", nil)
	writeFile(t, filepath.Join(root, "specs", "v0.5.0.md"), string(subjects.Spec))
	if _, err := svc.ActivateSpec("v0.5.0"); err != nil {
		t.Fatal(err)
	}
	for name, data := range subjects.SpecReviewFiles {
		writeFile(t, filepath.Join(root, filepath.FromSlash(path.Dir(subjects.SpecReviewManifestPath)), name), string(data))
	}
	session := "planning/reviews/decomposition/v0.5.0/decomposition-1"
	for name, data := range files {
		writeFile(t, filepath.Join(root, filepath.FromSlash(session), name), string(data))
	}
	return ReviewedImportInput{
		DraftPath: session + "/draft.json", ExpectSHA256: digestRaw(files["draft.json"]),
		ReviewManifestPath: session + "/manifest.json", ExpectReviewSHA256: digestRaw(files["manifest.json"]),
	}
}

func TestReviewedImportPreviewsAndAppliesInBothStorageModes(t *testing.T) {
	for _, storage := range reviewedImportStorages {
		t.Run(storage.name, func(t *testing.T) {
			svc := storage.setup(t)
			input := seedPublishedDecomposition(t, svc)

			before := snapshotTree(t, svc.paths.RepoRoot)
			preview, err := svc.PreviewReviewedImport(input)
			if err != nil {
				t.Fatalf("preview: %v", err)
			}
			if after := snapshotTree(t, svc.paths.RepoRoot); !maps.Equal(before, after) {
				t.Fatal("preview changed the repository")
			}
			// The seeded spec has two areas, and only the imported tasks cover them.
			if preview.Applied || len(preview.Tasks) != 2 || preview.Coverage.CoveredAreas != 2 {
				t.Fatalf("preview = %+v", preview)
			}
			assertImportV2ResultMembers(t, preview)

			applied, err := svc.ApplyReviewedImport(input)
			if err != nil {
				t.Fatalf("apply: %v", err)
			}
			preview.Applied = true
			if !reflect.DeepEqual(applied, preview) {
				t.Fatalf("apply = %+v, want its preview %+v", applied, preview)
			}
			if validation, err := svc.Validate(); err != nil || !validation.Valid {
				t.Fatalf("validate after apply = %+v, %v", validation, err)
			}
			first := readFileString(t, filepath.Join(svc.paths.StorageRoot, filepath.FromSlash(applied.Tasks[0].Path)))
			if !strings.HasSuffix(first, "\n---\n\n# "+applied.Tasks[0].TaskID+" First task\n\n"+reviewedImportBody) {
				t.Fatalf("task does not hold the exact reviewed body: %q", first)
			}
			if strings.Contains(first, "loop_policy:") || strings.Contains(first, "loop_reason:") {
				t.Fatalf("imported task must remain implicitly held: %q", first)
			}
			if _, err := os.Stat(filepath.Join(svc.paths.RepoRoot, "planning")); storage.name == "local" && !os.IsNotExist(err) {
				t.Fatalf("local import wrote outside the overlay: %v", err)
			}
		})
	}
}

func assertImportV2ResultMembers(t *testing.T, result ReviewedImportResult) {
	t.Helper()
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(data, &members); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"applied", "coverage", "draft_sha256", "review_manifest_path", "review_manifest_sha256",
		"review_session_id", "schema_version", "target", "tasks", "validation",
	}
	if got := slices.Sorted(maps.Keys(members)); !slices.Equal(got, want) {
		t.Fatalf("result members = %v, want ImportV2ApplyResult %v", got, want)
	}
	if string(members["validation"]) != `{"valid":true,"violations":[]}` {
		t.Fatalf("validation = %s", members["validation"])
	}
}

func TestReviewedImportRefusesTheSameInPreviewAndApply(t *testing.T) {
	stale := strings.Repeat("0", 64)
	tests := []struct {
		name string
		// storage limits a case whose outcome cannot depend on the storage mode.
		storage string
		prepare func(*testing.T, *Service, *ReviewedImportInput)
		code    string
		message string
	}{
		{"stale draft digest", "", func(_ *testing.T, _ *Service, in *ReviewedImportInput) { in.ExpectSHA256 = stale },
			MachineCodeSourceChanged, "draft.json"},
		{"stale manifest digest", "", func(_ *testing.T, _ *Service, in *ReviewedImportInput) { in.ExpectReviewSHA256 = stale },
			MachineCodeSourceChanged, "manifest.json"},
		{"missing session", "", func(_ *testing.T, _ *Service, in *ReviewedImportInput) {
			in.DraftPath = strings.Replace(in.DraftPath, "decomposition-1", "missing", 1)
			in.ReviewManifestPath = strings.Replace(in.ReviewManifestPath, "decomposition-1", "missing", 1)
		}, MachineCodeInvalidArguments, "does not exist"},
		{"physical overlay path", "local", func(_ *testing.T, _ *Service, in *ReviewedImportInput) {
			in.DraftPath = localStorageRoot + "/" + in.DraftPath
			in.ReviewManifestPath = localStorageRoot + "/" + in.ReviewManifestPath
		}, MachineCodeInvalidProposal, "logical path"},
		{"blocked task destination", "committed", func(t *testing.T, svc *Service, _ *ReviewedImportInput) {
			if err := os.Mkdir(filepath.Join(svc.paths.TasksDir, "T-241-first-task.md"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, MachineCodeRepositoryInvalid, "is a directory"},
		{"invalid verification evidence", "committed", func(t *testing.T, svc *Service, _ *ReviewedImportInput) {
			writeFile(t, verifySeededDependency(t, svc), "{}")
		}, MachineCodeValidationFailed, "valid repository baseline: task T-240"},
		{"legacy post-spec review", "committed", func(t *testing.T, svc *Service, in *ReviewedImportInput) {
			_, subjects := decompositionGolden()
			reviewDir := filepath.Join(svc.paths.StorageRoot, filepath.FromSlash(path.Dir(subjects.SpecReviewManifestPath)))
			if err := os.RemoveAll(reviewDir); err != nil {
				t.Fatal(err)
			}
			legacy := legacySpecReviewForDecomposition(subjects.Spec)
			for name, data := range legacy {
				writeFile(t, filepath.Join(reviewDir, name), string(data))
			}
			manifestFile := filepath.Join(svc.paths.StorageRoot, filepath.FromSlash(in.ReviewManifestPath))
			manifest := strings.Replace(readFileString(t, manifestFile), digestRaw(subjects.SpecReviewFiles["manifest.json"]), digestRaw(legacy["manifest.json"]), 1)
			writeFile(t, manifestFile, manifest)
			in.ExpectReviewSHA256 = digestRaw([]byte(manifest))
		}, MachineCodeInvalidProposal, "schema_version 2"},
	}
	for _, storage := range reviewedImportStorages {
		for _, test := range tests {
			if test.storage != "" && test.storage != storage.name {
				continue
			}
			t.Run(storage.name+"/"+test.name, func(t *testing.T) {
				svc := storage.setup(t)
				input := seedPublishedDecomposition(t, svc)
				test.prepare(t, svc, &input)
				before := snapshotTree(t, svc.paths.RepoRoot)
				for form, run := range map[string]func(ReviewedImportInput) (ReviewedImportResult, error){
					"preview": svc.PreviewReviewedImport, "apply": svc.ApplyReviewedImport,
				} {
					_, err := run(input)
					if err == nil || MachineFailureFor(err).Code != test.code || !strings.Contains(err.Error(), test.message) {
						t.Errorf("%s = %v (%s), want %s naming %q", form, err, MachineFailureFor(err).Code, test.code, test.message)
					}
				}
				if after := snapshotTree(t, svc.paths.RepoRoot); !maps.Equal(before, after) {
					t.Error("refusal changed the repository")
				}
			})
		}
	}
}

// verifySeededDependency verifies the seeded completed task and returns its report.
func verifySeededDependency(t *testing.T, svc *Service) string {
	t.Helper()
	result, err := svc.Verify(VerifyInput{TaskID: "T-240-implement-the-normative-review-schema-decoders", Result: "pass", Summary: "checked"})
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(svc.paths.RepoRoot, filepath.FromSlash(result.ArtifactDir), "report.json")
}

func TestReviewedImportRefusesAnInputChangedAfterItWasRead(t *testing.T) {
	svc := reviewedImportStorages[0].setup(t)
	input := seedPublishedDecomposition(t, svc)
	report := verifySeededDependency(t, svc)
	valid := readFileString(t, report)
	candidate, err := svc.reviewedImportCandidate(input)
	if err != nil {
		t.Fatal(err)
	}
	// Evidence is not a transaction input, but validate and recovery read it.
	writeFile(t, report, "{}")
	if err := durabletx.Check(svc.paths.LockRepository(), candidate.request); err == nil || !strings.Contains(err.Error(), "verification evidence") {
		t.Errorf("import with damaged evidence = %v, want a refusal", err)
	}
	writeFile(t, report, valid)
	writeFile(t, filepath.Join(svc.paths.StorageRoot, filepath.FromSlash(input.DraftPath)), "{}")
	failure := MachineFailureFor(svc.reviewedImportError("", durabletx.Check(svc.paths.LockRepository(), candidate.request)))
	if failure.Code != MachineCodeWriteConflict || len(failure.Snapshots) == 0 {
		t.Fatalf("raced input = %s with %d snapshots, want write_conflict with evidence", failure.Code, len(failure.Snapshots))
	}
}

// A kill after every candidate reached disk leaves the retained transaction as
// the only record that the import succeeded. Git may ignore the marker by then (T-558).
func TestRecoverAcceptsInterruptedReviewedImport(t *testing.T) {
	for _, mode := range []StorageMode{StorageCommitted, StorageLocal} {
		t.Run(string(mode), func(t *testing.T) {
			svc, git := workflowPublicationFixture(t, mode)
			if mode == StorageCommitted {
				writeFile(t, filepath.Join(svc.paths.GitCommonDir, "info", "exclude"), markerRelPath()+"\n")
				git("rm", "-q", "--cached", markerRelPath())
			}
			requireInterruptedImportRecovery(t, svc, mode == StorageLocal)
		})
	}
}

func requireInterruptedImportRecovery(t *testing.T, svc *Service, valid bool) {
	t.Helper()
	candidate, err := svc.reviewedImportCandidate(seedPublishedDecomposition(t, svc))
	if err != nil {
		t.Fatal(err)
	}
	// A consumed path outside the overlay would guard an absent file instead of
	// the reviewed bytes.
	for _, consumed := range candidate.request.Consumed {
		if consumed.Kind != durabletx.Managed {
			continue
		}
		if _, err := os.Stat(filepath.Join(svc.paths.StorageRoot, filepath.FromSlash(consumed.Path))); err != nil {
			t.Errorf("consumed path does not name an overlay file: %v", err)
		}
	}
	var members []recoverMember
	for _, member := range candidate.request.Members {
		original, err := os.ReadFile(filepath.Join(svc.paths.StorageRoot, filepath.FromSlash(member.Path)))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		members = append(members, recoverMember{
			kind: member.Kind, reported: member.Reported, path: member.Path,
			original: original, candidate: member.Content, present: true, onDisk: member.Content,
		})
	}
	fabricateRetained(t, svc.paths.LockRepository(), recoverFixtureID, "import", "candidate_published", members, "")

	result, err := svc.RecoverTransaction(context.Background(), recoverFixtureID, true)
	if err != nil || !result.Applied || result.Action != "accept_candidate" {
		t.Fatalf("recover = %+v, %v, want the accepted import", result, err)
	}
	if err := svc.CheckRecovery(); err != nil {
		t.Fatalf("recovery left the repository fenced: %v", err)
	}
	if validation, err := svc.Validate(); err != nil || validation.Valid != valid {
		t.Fatalf("validate after recovery = %+v, %v", validation, err)
	}
}
