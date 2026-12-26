package taskrail

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/tessariq/taskrail/internal/durabletx"
	"github.com/tessariq/taskrail/internal/repolock"
	"github.com/tessariq/taskrail/internal/repotx"
	"gopkg.in/yaml.v3"
)

// ReviewedImportInput names one published decomposition by the logical paths and
// exact digests the operator reviewed. The paths never carry the physical
// overlay prefix of local storage.
type ReviewedImportInput struct {
	DraftPath          string
	ExpectSHA256       string
	ReviewManifestPath string
	ExpectReviewSHA256 string
}

// ReviewedImportResult is the companion's ImportV2ApplyResult. A preview differs
// from the apply it predicts only in Applied.
type ReviewedImportResult struct {
	SchemaVersion        int              `json:"schema_version"`
	Target               string           `json:"target"`
	Applied              bool             `json:"applied"`
	ReviewSessionID      string           `json:"review_session_id"`
	DraftSHA256          string           `json:"draft_sha256"`
	ReviewManifestPath   string           `json:"review_manifest_path"`
	ReviewManifestSHA256 string           `json:"review_manifest_sha256"`
	Tasks                []CreatedTaskRef `json:"tasks"`
	Coverage             CoverageReport   `json:"coverage"`
	Validation           ValidationResult `json:"validation"`
	Warnings             []Warning        `json:"-"`
}

// PreviewReviewedImport reports what ApplyReviewedImport would create. Both build
// the same candidate and run the same transaction checks; the preview takes no
// lock and writes nothing.
func (s *Service) PreviewReviewedImport(input ReviewedImportInput) (ReviewedImportResult, error) {
	return stableRead(func() (ReviewedImportResult, error) {
		candidate, err := s.reviewedImportCandidate(input)
		if err != nil {
			return ReviewedImportResult{}, err
		}
		if err := durabletx.Check(s.paths.LockRepository(), candidate.request); err != nil {
			return ReviewedImportResult{}, s.reviewedImportError("", err)
		}
		return candidate.result, nil
	})
}

// ApplyReviewedImport creates the tasks of one published decomposition in a
// single durable transaction.
func (s *Service) ApplyReviewedImport(input ReviewedImportInput) (result ReviewedImportResult, err error) {
	transactionID, err := newMigrationTransactionID()
	if err != nil {
		return ReviewedImportResult{}, err
	}
	lock, err := acquireMutationLock(context.Background(), repolock.Request{
		Repository: s.paths.LockRepository(), Command: "import", TransactionID: transactionID,
		Capability: repolock.Capability{Commands: []string{"import"}},
	})
	if err != nil {
		return ReviewedImportResult{}, writerLockError(err)
	}
	defer func() {
		if releaseErr := lock.Release(); releaseErr != nil && err == nil {
			err = WithMachineFailure(MachineFailure{Code: MachineCodeRepositoryInvalid, Applied: true}, releaseErr)
		}
	}()
	candidate, err := s.reviewedImportCandidate(input)
	if err != nil {
		return ReviewedImportResult{}, err
	}
	if _, err := durabletx.Run(context.Background(), lock, s.paths.LockRepository(), candidate.request); err != nil {
		return ReviewedImportResult{}, s.reviewedImportError(transactionID, err)
	}
	candidate.result.Applied = true
	return candidate.result, nil
}

// reviewedImportCandidate is the result to report and the transaction that
// makes it true.
type reviewedImportCandidate struct {
	result  ReviewedImportResult
	request durabletx.Request
}

// reviewedImportCandidate makes every check of a reviewed import that needs no
// transaction, so preview and apply cannot differ in one.
func (s *Service) reviewedImportCandidate(input ReviewedImportInput) (reviewedImportCandidate, error) {
	var none reviewedImportCandidate
	// An unmarked repository reads as layout 1, whose upgrade advice would fail
	// when there is nothing to upgrade.
	if _, marked, err := readMarker(s.paths.RepoRoot); err != nil {
		return none, err
	} else if !marked && !exists(s.paths.StateFile) {
		return none, WithMachineErrorCode(MachineCodeNotInitialized,
			errors.New("reviewed import requires an initialized repository; run taskrail init, or taskrail init --local for ignored local storage"))
	}
	if err := s.requireCurrentLayout("reviewed import"); err != nil {
		return none, err
	}
	if err := s.validateWriterStorage(); err != nil {
		return none, err
	}
	files, err := s.readPublishedDecomposition(input)
	if err != nil {
		return none, err
	}
	state, tasks, err := s.loadStateAndTasks()
	if err != nil {
		return none, err
	}
	reviewed, err := s.decodePublishedDecomposition(input, files, state, tasks)
	if err != nil {
		return none, err
	}
	if baseline := s.validateLedger(state, tasks); !baseline.Valid {
		return none, WithMachineErrorCode(MachineCodeValidationFailed,
			fmt.Errorf("reviewed import requires a valid repository baseline: %s", strings.Join(baseline.Violations, "; ")))
	}
	draft := ImportDraft{SchemaVersion: 2, Target: string(TargetTasks), Tasks: reviewed.bundle.Draft.Tasks}
	if err := s.preflightImportDraft(tasks, draft); err != nil {
		return none, WithMachineErrorCode(MachineCodeInvalidProposal, err)
	}
	created, published, preview, err := s.buildImportCandidate(draft, state, tasks, true)
	if err != nil {
		return none, err
	}
	stateBytes, err := s.marshalState(state)
	if err != nil {
		return none, err
	}
	published = append([]repotx.Candidate{managedCandidate(s.reportedStatePath(), s.paths.StateFile, stateBytes)}, published...)
	consumed, err := s.reviewedImportConsumedPaths(preview, preview[len(tasks):], published, reviewed)
	if err != nil {
		return none, err
	}
	inputs, err := snapshotImportInputs(candidatePaths(consumed, published))
	if err != nil {
		return none, err
	}
	return reviewedImportCandidate{
		result: ReviewedImportResult{
			SchemaVersion: 2, Target: draft.Target, ReviewSessionID: reviewed.bundle.Manifest.SessionID,
			DraftSHA256: input.ExpectSHA256, ReviewManifestPath: input.ReviewManifestPath, ReviewManifestSHA256: input.ExpectReviewSHA256,
			Tasks: created.Tasks, Coverage: computeCoverage(reviewed.spec, state.Frontmatter.ActiveSpecPath, preview),
			Validation: ValidationResult{Valid: true, Violations: []string{}}, Warnings: created.Warnings,
		},
		request: durabletx.Request{
			Command: "import", Consumed: durableImportPaths(consumed), Members: durableImportMembers(published),
			Validate: func(evidence []durabletx.Evidence) error {
				if durableBeforeCandidate(evidence) && !sameImportInputs(inputs) {
					return errImportInputChanged
				}
				if validation := s.validateLedger(state, preview); !validation.Valid {
					return fmt.Errorf("import candidate failed validation: %s", strings.Join(validation.Violations, "; "))
				}
				return nil
			},
		},
	}, nil
}

// readPublishedDecomposition reads the complete bundle through active storage
// and holds the named draft and manifest to their expected digests.
func (s *Service) readPublishedDecomposition(input ReviewedImportInput) (map[string][]byte, error) {
	if !reviewDigest.MatchString(input.ExpectSHA256) || !reviewDigest.MatchString(input.ExpectReviewSHA256) {
		return nil, WithMachineErrorCode(MachineCodeInvalidDigest, errors.New("reviewed import requires lower-case expected draft and manifest SHA-256 digests"))
	}
	directory := path.Dir(input.DraftPath)
	if input.DraftPath != path.Join(directory, "draft.json") || input.ReviewManifestPath != path.Join(directory, "manifest.json") {
		return nil, invalidArgumentsf("reviewed import requires the canonical logical paths of draft.json and manifest.json in one published directory")
	}
	root := path.Join(s.paths.LogicalPlanningDir, "reviews", "decomposition")
	if path.Dir(path.Dir(directory)) != root || !isPortableReviewKey(path.Base(directory)) {
		return nil, WithMachineErrorCode(MachineCodeInvalidProposal,
			fmt.Errorf("reviewed draft is not a published decomposition: name it by its logical path under %s/<version>/<session>", root))
	}
	files, _, err := s.readReviewDirectory(directory, "published decomposition")
	if err != nil {
		return nil, err
	}
	for _, subject := range []struct{ path, digest string }{
		{input.DraftPath, input.ExpectSHA256}, {input.ReviewManifestPath, input.ExpectReviewSHA256},
	} {
		data, found := files[path.Base(subject.path)]
		if !found {
			return nil, invalidArgumentsf("published decomposition file %s does not exist", subject.path)
		}
		if digestRaw(data) != subject.digest {
			return nil, WithMachineErrorCode(MachineCodeSourceChanged, fmt.Errorf("%s does not match its expected SHA-256", subject.path))
		}
	}
	return files, nil
}

// publishedDecomposition is one decoded bundle with the evidence it binds.
type publishedDecomposition struct {
	directory       string
	bundle          DecompositionBundle
	spec            string
	specReviewFiles map[string][]byte
}

// decodePublishedDecomposition proves the bundle's bindings to the active spec,
// the post-spec review it cites, and the directory it was published under.
func (s *Service) decodePublishedDecomposition(input ReviewedImportInput, files map[string][]byte, state *State, tasks []*Task) (publishedDecomposition, error) {
	out := publishedDecomposition{directory: path.Dir(input.ReviewManifestPath)}
	refuse := func(err error) (publishedDecomposition, error) {
		return publishedDecomposition{}, WithMachineErrorCode(MachineCodeInvalidProposal, err)
	}
	version := state.Frontmatter.ActiveSpecVersion
	if path.Base(path.Dir(out.directory)) != version {
		return refuse(errors.New("published decomposition directory does not match selected spec version"))
	}
	manifest, err := decodeDecompositionManifest(files["manifest.json"])
	if err != nil {
		return refuse(fmt.Errorf("manifest.json: %w", err))
	}
	if manifest.SpecPath != state.Frontmatter.ActiveSpecPath {
		return refuse(errors.New("reviewed import must target the selected active spec"))
	}
	if out.spec, err = s.readActiveSpec(manifest.SpecPath); err != nil {
		return publishedDecomposition{}, err
	}
	if out.specReviewFiles, err = s.readDecompositionSpecReview(manifest.SpecReviewManifestPath, version); err != nil {
		return publishedDecomposition{}, err
	}
	taskIDs := make(map[string]struct{}, len(tasks))
	for _, task := range tasks {
		taskIDs[task.Frontmatter.ID] = struct{}{}
	}
	out.bundle, err = DecodeDecompositionBundle(files, DecompositionSubjects{
		SpecPath: manifest.SpecPath, Spec: []byte(out.spec), SpecReviewManifestPath: manifest.SpecReviewManifestPath,
		SpecReviewFiles: out.specReviewFiles, TaskIDs: taskIDs,
	})
	if err != nil {
		return refuse(err)
	}
	if path.Base(out.directory) != out.bundle.Manifest.SessionID {
		return refuse(errors.New("published decomposition directory does not match manifest session identity"))
	}
	return out, nil
}

// reviewedImportConsumedPaths is the consumed set of a reviewed import: the
// writer's ordinary reads minus anything it publishes, plus every file of the
// published decomposition and of the post-spec review it cites.
func (s *Service) reviewedImportConsumedPaths(preview, created []*Task, published []repotx.Candidate, reviewed publishedDecomposition) ([]repotx.Path, error) {
	consumed, err := writerConsumedPaths(s.paths, preview, created...)
	if err != nil {
		return nil, err
	}
	consumed = importApplyUnpublished(consumed, published)
	for _, review := range []struct {
		directory string
		files     map[string][]byte
	}{
		{reviewed.directory, reviewed.bundle.Raw},
		{path.Dir(reviewed.bundle.Manifest.SpecReviewManifestPath), reviewed.specReviewFiles},
	} {
		physical, err := s.paths.physicalManagedPath(review.directory)
		if err != nil {
			return nil, err
		}
		for name := range review.files {
			consumed = append(consumed, repotx.Path{Kind: repotx.Managed, Reported: path.Join(review.directory, name), Physical: filepath.Join(physical, name)})
		}
	}
	return consumed, nil
}

// reviewedImportError reports a refused or interrupted transaction with its own
// code and the recovery it leaves behind.
func (s *Service) reviewedImportError(transactionID string, err error) error {
	mapped := s.mapMigrationFailure(transactionID, err)
	if !errors.Is(err, errImportInputChanged) {
		return mapped
	}
	// The validator found the race, so the transaction reports a failed validation.
	failure := MachineFailureFor(mapped)
	failure.Code = MachineCodeWriteConflict
	return WithMachineFailure(failure, err)
}

func durableImportPaths(paths []repotx.Path) []durabletx.Path {
	result := make([]durabletx.Path, len(paths))
	for i, input := range paths {
		result[i] = durabletx.Path{Kind: durabletx.PathKind(input.Kind), Reported: input.Reported, Path: input.Reported}
	}
	return result
}

func durableImportMembers(candidates []repotx.Candidate) []durabletx.Member {
	result := make([]durabletx.Member, len(candidates))
	for i, candidate := range candidates {
		result[i] = durabletx.Member{Kind: durabletx.PathKind(candidate.Kind), Reported: candidate.Reported, Path: candidate.Reported, Content: candidate.Content}
	}
	return result
}

func durableBeforeCandidate(evidence []durabletx.Evidence) bool {
	for _, entry := range evidence {
		if entry.CurrentSHA256 != entry.OriginalSHA256 {
			return false
		}
	}
	return true
}

func marshalReviewedTask(frontmatter TaskFrontmatter, body string) ([]byte, error) {
	data, err := yaml.Marshal(frontmatter)
	if err != nil {
		return nil, fmt.Errorf("marshal reviewed task frontmatter: %w", err)
	}
	var out bytes.Buffer
	out.WriteString("---\n")
	out.Write(data)
	out.WriteString("---\n\n")
	out.WriteString(body)
	return out.Bytes(), nil
}
