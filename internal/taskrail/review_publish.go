package taskrail

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/tessariq/taskrail/internal/durablefs"
	"github.com/tessariq/taskrail/internal/repolock"
	"github.com/tessariq/taskrail/internal/reviewdir"
)

// ReviewPublishInput selects one review proposal and binds it to its reviewed
// subjects. Each review type supplies a type-specific adapter to the shared
// directory publisher.
type ReviewPublishInput struct {
	Type                   string
	Proposal               string
	Destination            string
	Spec                   string
	TaskID                 string
	ExpectTaskSHA256       string
	ExpectSpecSHA256       string
	SpecReview             string
	ExpectSpecReviewSHA256 string
	Memory                 string
	ExpectMemorySHA256     string
	ExpectMemoryAbsent     bool
	ExpectHead             string
	ExpectProductSHA256    string
	DryRun                 bool

	// These retain Cobra's selected-type flag boundary when an explicitly empty
	// flag would otherwise be indistinguishable from an omitted one.
	SpecFlagSet                   bool
	TaskFlagSet                   bool
	ExpectTaskSHA256FlagSet       bool
	SpecReviewFlagSet             bool
	ExpectSpecReviewSHA256FlagSet bool
	TaskFlagsProvided             bool
	DecompositionFlagsProvided    bool
	WorkflowFlagsProvided         bool
}

type ReviewPublishFile struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	SHA256      string `json:"sha256"`
}

type ReviewPublishSubject struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type ReviewPublishResult struct {
	Type        string                 `json:"type"`
	Applied     bool                   `json:"applied"`
	Proposal    string                 `json:"proposal"`
	Destination string                 `json:"destination"`
	Files       []ReviewPublishFile    `json:"files"`
	Subjects    []ReviewPublishSubject `json:"subjects"`
	Validation  ValidationResult       `json:"validation"`
	Transaction any                    `json:"transaction"`
}

type taskReviewPublication struct {
	proposal     string
	destination  string
	proposalFile []byte
	config       []byte
	task         []byte
	spec         []byte
	taskPath     string
	specPath     string
	taskSHA256   string
	specSHA256   string
	review       TaskReview
	prompt       reviewPromptSnapshot
}

type specReviewPublication struct {
	proposal    string
	destination string
	config      []byte
	spec        []byte
	specPath    string
	specSHA256  string
	bundle      SpecReviewBundle
	prompts     []reviewPromptSnapshot
}

// reviewPromptSnapshot retains publication-time prompt bytes without carrying a
// replacement path into the durable review artifact.
type reviewPromptSnapshot struct {
	source   string
	template []byte
}

type reviewParent struct {
	path     string
	identity durablefs.Identity
}

var (
	testHookAfterReviewParent               func()
	testHookBeforeTaskReviewCommit          func()
	testHookBeforeDecompositionReviewCommit func()
)

type decompositionReviewPublication struct {
	proposal, destination, specPath, specReviewPath string
	config, spec, specReview                        []byte
	specSHA256, specReviewSHA256                    string
	bundle                                          DecompositionBundle
	prompts                                         []reviewPromptSnapshot
}

type workflowReviewPublication struct {
	proposal, memory, destination string
	report, index                 []byte
	subjects                      WorkflowSubjects
	reviewID                      string
	prompt                        reviewPromptSnapshot
}

// ReviewPublish validates a proposal without writing in preview mode. Apply
// repeats the complete observation after taking the writer lock, then delegates
// the single no-clobber directory commit to reviewdir.
func (s *Service) ReviewPublish(input ReviewPublishInput) (ReviewPublishResult, error) {
	if err := s.paths.ensureStorageCapability(); err != nil {
		return ReviewPublishResult{}, err
	}
	if err := validateReviewPublishInput(input); err != nil {
		return ReviewPublishResult{}, err
	}
	if err := refuseDelegatedWriter("review publish"); err != nil {
		return ReviewPublishResult{}, err
	}
	result, err := s.publishReview(input)
	if err != nil {
		return ReviewPublishResult{}, err
	}
	// No rule of validate reads a review, so a preview needs no candidate.
	if result.Validation, err = s.Validate(); err != nil {
		return ReviewPublishResult{}, WithMachineFailure(MachineFailure{Code: MachineCodeRepositoryInvalid, Applied: result.Applied}, err)
	}
	return result, nil
}

func (s *Service) publishReview(input ReviewPublishInput) (ReviewPublishResult, error) {
	switch reviewdir.Type(input.Type) {
	case reviewdir.TypeTask:
		return s.reviewPublishTask(input)
	case reviewdir.TypeSpec:
		return s.reviewPublishSpec(input)
	case reviewdir.TypeDecomposition:
		return s.publishDecompositionReview(input)
	case reviewdir.Type("workflow"):
		return s.publishWorkflowReview(input)
	default:
		return ReviewPublishResult{}, invalidArgumentsf("unsupported review type %q", input.Type)
	}
}

func (s *Service) reviewPublishTask(input ReviewPublishInput) (ReviewPublishResult, error) {
	candidate, err := s.taskReviewPublication(input)
	if err != nil {
		return ReviewPublishResult{}, err
	}
	result := candidate.result(false)
	if input.DryRun {
		return result, nil
	}
	if err := s.requireCurrentLayout("review publish"); err != nil {
		return ReviewPublishResult{}, err
	}
	own, err := acquireMutationLock(context.Background(), repolock.Request{
		Repository: s.paths.LockRepository(),
		Command:    "review publish",
		Capability: repolock.Capability{Commands: []string{"review publish"}},
	})
	if err != nil {
		return ReviewPublishResult{}, writerLockError(err)
	}
	defer func() { _ = own.Release() }()
	if err := s.validateWriterStorage(); err != nil {
		return ReviewPublishResult{}, err
	}
	// Re-read after lock acquisition so preview evidence is never reused for an
	// apply against changed proposal or reviewed-subject bytes.
	candidate, err = s.taskReviewPublication(input)
	if err != nil {
		return ReviewPublishResult{}, err
	}
	parents, err := s.ensureReviewParent(own, candidate.destination)
	if err != nil {
		return ReviewPublishResult{}, reviewPublishError(err)
	}
	if testHookAfterReviewParent != nil {
		testHookAfterReviewParent()
	}
	request := reviewdir.Request{
		Type:        reviewdir.TypeTask,
		ReviewsRoot: path.Join(s.paths.LogicalPlanningDir, "reviews"),
		Destination: candidate.destination,
		Files:       []reviewdir.File{{Name: "review.json", Content: candidate.proposalFile}},
		Validate: func(_ reviewdir.Type, files []reviewdir.File) error {
			current, err := s.taskReviewPublication(input)
			if err != nil {
				return err
			}
			if !sameTaskReviewPublication(candidate, current) || len(files) != 1 || string(files[0].Content) != string(candidate.proposalFile) {
				return WithMachineErrorCode(MachineCodeWriteConflict, fmt.Errorf("review publication inputs changed before commit"))
			}
			return nil
		},
		ValidateCommit: func() error {
			if testHookBeforeTaskReviewCommit != nil {
				testHookBeforeTaskReviewCommit()
			}
			current, err := s.taskReviewPublication(input)
			if err != nil {
				return err
			}
			if !sameTaskReviewPublication(candidate, current) {
				return WithMachineErrorCode(MachineCodeWriteConflict, fmt.Errorf("review publication inputs changed before commit"))
			}
			return nil
		},
	}
	if _, err := reviewdir.Publish(context.Background(), own, request); err != nil {
		err = errors.Join(err, s.removeReviewParents(own, parents))
		return ReviewPublishResult{}, reviewPublishError(err)
	}
	result = candidate.result(true)
	return result, nil
}

func (s *Service) reviewPublishSpec(input ReviewPublishInput) (ReviewPublishResult, error) {
	candidate, err := s.specReviewPublication(input)
	if err != nil {
		return ReviewPublishResult{}, err
	}
	result := candidate.result(false)
	if input.DryRun {
		return result, nil
	}
	if err := s.requireCurrentLayout("review publish"); err != nil {
		return ReviewPublishResult{}, err
	}
	own, err := acquireMutationLock(context.Background(), repolock.Request{
		Repository: s.paths.LockRepository(),
		Command:    "review publish",
		Capability: repolock.Capability{Commands: []string{"review publish"}},
	})
	if err != nil {
		return ReviewPublishResult{}, writerLockError(err)
	}
	defer func() { _ = own.Release() }()
	if err := s.validateWriterStorage(); err != nil {
		return ReviewPublishResult{}, err
	}
	candidate, err = s.specReviewPublication(input)
	if err != nil {
		return ReviewPublishResult{}, err
	}
	parents, err := s.ensureReviewParent(own, candidate.destination)
	if err != nil {
		return ReviewPublishResult{}, reviewPublishError(err)
	}
	if testHookAfterReviewParent != nil {
		testHookAfterReviewParent()
	}
	request := reviewdir.Request{
		Type:        reviewdir.TypeSpec,
		ReviewsRoot: path.Join(s.paths.LogicalPlanningDir, "reviews"),
		Destination: candidate.destination,
		Files:       candidate.files(),
		Validate: func(_ reviewdir.Type, files []reviewdir.File) error {
			current, err := s.specReviewPublication(input)
			if err != nil {
				return err
			}
			if !sameSpecReviewPublication(candidate, current) || !sameReviewFiles(files, candidate.files()) {
				return WithMachineErrorCode(MachineCodeWriteConflict, fmt.Errorf("review publication inputs changed before commit"))
			}
			return nil
		},
		ValidateCommit: func() error {
			current, err := s.specReviewPublication(input)
			if err != nil {
				return err
			}
			if !sameSpecReviewPublication(candidate, current) {
				return WithMachineErrorCode(MachineCodeWriteConflict, fmt.Errorf("review publication inputs changed before commit"))
			}
			return nil
		},
	}
	if _, err := reviewdir.Publish(context.Background(), own, request); err != nil {
		err = errors.Join(err, s.removeReviewParents(own, parents))
		return ReviewPublishResult{}, reviewPublishError(err)
	}
	return candidate.result(true), nil
}

func validateReviewPublishInput(input ReviewPublishInput) error {
	switch input.Type {
	case string(reviewdir.TypeTask):
		if input.WorkflowFlagsProvided || input.DecompositionFlagsProvided || input.Spec != "" || input.SpecReview != "" || input.ExpectSpecReviewSHA256 != "" {
			return invalidArgumentsf("task review publication does not accept decomposition flags")
		}
	case string(reviewdir.TypeSpec):
		if input.WorkflowFlagsProvided || input.TaskFlagsProvided || input.TaskID != "" || input.ExpectTaskSHA256 != "" || input.SpecReviewFlagSet || input.ExpectSpecReviewSHA256FlagSet || input.SpecReview != "" || input.ExpectSpecReviewSHA256 != "" {
			return invalidArgumentsf("spec review publication does not accept task or decomposition-only flags")
		}
	case string(reviewdir.TypeDecomposition):
		if input.WorkflowFlagsProvided || input.TaskFlagsProvided || input.TaskID != "" || input.ExpectTaskSHA256 != "" {
			return invalidArgumentsf("decomposition review publication does not accept task flags")
		}
	case "workflow":
		if input.TaskFlagsProvided || input.SpecReviewFlagSet || input.ExpectSpecReviewSHA256FlagSet {
			return invalidArgumentsf("workflow review publication does not accept task or decomposition flags")
		}
	default:
		return invalidArgumentsf("unsupported review type %q", input.Type)
	}
	return nil
}

// ensureReviewParent creates only the namespace leading to an absent session.
// The session directory itself remains the publisher's sole commit point.
func (s *Service) ensureReviewParent(own *repolock.Lock, destination string) ([]reviewParent, error) {
	root, err := durablefs.OpenAt(s.paths.StorageRoot, s.paths.LockRepository(), own)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var created []reviewParent
	cleanup := func(cause error) ([]reviewParent, error) {
		for i := len(created) - 1; i >= 0; i-- {
			cause = errors.Join(cause, root.RemoveDirExpected(created[i].path, created[i].identity))
		}
		return nil, cause
	}
	parts := strings.Split(path.Dir(destination), "/")
	for i := range parts {
		current := strings.Join(parts[:i+1], "/")
		tree, err := durablefs.ObserveTree(s.paths.StorageRoot, current)
		if err != nil {
			return cleanup(err)
		}
		if tree.Present {
			continue
		}
		dir, err := root.Mkdir(current, 0o755)
		if dir != nil {
			created = append(created, reviewParent{path: current, identity: dir.Identity})
		}
		if err != nil {
			return cleanup(err)
		}
		if err := root.SyncDir(dir.Path); err != nil {
			return cleanup(err)
		}
	}
	return created, nil
}

func (s *Service) removeReviewParents(own *repolock.Lock, parents []reviewParent) error {
	root, err := durablefs.OpenAt(s.paths.StorageRoot, s.paths.LockRepository(), own)
	if err != nil {
		return err
	}
	defer root.Close()
	var problems []error
	for i := len(parents) - 1; i >= 0; i-- {
		if err := root.RemoveDirExpected(parents[i].path, parents[i].identity); err != nil && !errors.Is(err, os.ErrNotExist) {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

func (s *Service) taskReviewPublication(input ReviewPublishInput) (taskReviewPublication, error) {
	var out taskReviewPublication
	if input.TaskID == "" || input.Proposal == "" || input.Destination == "" {
		return out, invalidArgumentsf("task review publication requires task, proposal, and destination")
	}
	if input.Spec != "" || input.SpecFlagSet {
		return out, invalidArgumentsf("task review publication does not accept spec flags")
	}
	if !reviewDigest.MatchString(input.ExpectTaskSHA256) || !reviewDigest.MatchString(input.ExpectSpecSHA256) {
		return out, WithMachineErrorCode(MachineCodeInvalidDigest, fmt.Errorf("expected task and spec digests must be lower-case 64-hex"))
	}
	proposal, err := s.reviewProposalPath(input.Proposal, reviewdir.TypeTask)
	if err != nil {
		return out, err
	}
	if err := s.requireTransientProposal(proposal); err != nil {
		return out, err
	}
	tree, err := durablefs.ObserveTree(s.paths.RepoRoot, proposal)
	if err != nil || !tree.Present || len(tree.Entries) != 1 || tree.Entries[0].Directory || tree.Entries[0].Path != "review.json" {
		return out, reviewInputError("inspect task review proposal", err)
	}
	proposalFile, _, err := durablefs.ReadFile(s.paths.RepoRoot, path.Join(proposal, "review.json"), reviewFileLimit)
	if err != nil {
		return out, reviewInputError("read task review proposal", err)
	}
	review, err := DecodeTaskReview(proposalFile)
	if err != nil {
		return out, WithMachineErrorCode(MachineCodeInvalidProposal, err)
	}
	prompt, err := s.resolveReviewPromptBinding(review.Binding)
	if err != nil {
		return out, err
	}
	destination := path.Clean(input.Destination)
	if destination != input.Destination || destination != path.Join(s.paths.LogicalPlanningDir, "reviews", "task", input.TaskID, review.SessionID) {
		return out, WithMachineErrorCode(MachineCodeInvalidProposal, fmt.Errorf("task review destination does not match task and session identity"))
	}
	if path.Base(proposal) != review.SessionID {
		return out, WithMachineErrorCode(MachineCodeInvalidProposal, fmt.Errorf("task review proposal does not match session identity"))
	}
	destinationTree, err := durablefs.ObserveTree(s.paths.StorageRoot, destination)
	if err != nil {
		return out, reviewInputError("inspect task review destination", err)
	}
	if destinationTree.Present {
		return out, WithMachineErrorCode(MachineCodeDestinationExists, fmt.Errorf("task review destination already exists"))
	}
	sources, err := s.reviewPublishTaskSources(input.TaskID)
	if err != nil {
		return out, err
	}
	task, taskBytes, specFile, specBytes := sources.task, sources.taskBytes, sources.specFile, sources.specBytes
	config, err := s.reviewPublishConfig()
	if err != nil {
		return out, err
	}
	out = taskReviewPublication{proposal: proposal, destination: destination, proposalFile: proposalFile, config: config, task: taskBytes, spec: specBytes, taskPath: task.Path, specPath: s.paths.logicalManagedPath(specFile), taskSHA256: digestRaw(taskBytes), specSHA256: digestRaw(specBytes), review: review, prompt: prompt}
	if out.taskSHA256 != input.ExpectTaskSHA256 || out.specSHA256 != input.ExpectSpecSHA256 || review.TaskID != input.TaskID || review.TaskPath != task.Path || review.TaskSHA256 != out.taskSHA256 || review.SpecPath != out.specPath || review.SpecSHA256 != out.specSHA256 {
		return taskReviewPublication{}, WithMachineErrorCode(MachineCodeSourceChanged, fmt.Errorf("task review bindings do not match current task and spec snapshots"))
	}
	return out, nil
}

func (s *Service) reviewPublishConfig() ([]byte, error) {
	configRel, err := filepath.Rel(s.paths.RepoRoot, s.paths.ConfigFile)
	if err != nil {
		return nil, err
	}
	config, _, err := durablefs.ReadFile(s.paths.RepoRoot, filepath.ToSlash(configRel), 1<<20)
	if err != nil {
		return nil, reviewInputError("read Taskrail configuration", err)
	}
	return config, nil
}

type reviewPublishTaskSnapshot struct {
	task      *Task
	taskBytes []byte
	specFile  string
	specBytes []byte
}

// reviewPublishTaskSources reads the reviewed task and the spec it references
// from durable storage, rejecting a task whose identity changed mid-read.
func (s *Service) reviewPublishTaskSources(taskID string) (reviewPublishTaskSnapshot, error) {
	tasks, err := s.loadTasks()
	if err != nil {
		return reviewPublishTaskSnapshot{}, err
	}
	var task *Task
	for _, candidate := range tasks {
		if candidate.Frontmatter.ID == taskID {
			task = candidate
			break
		}
	}
	if task == nil {
		return reviewPublishTaskSnapshot{}, WithMachineErrorCode(MachineCodeTaskNotFound, fmt.Errorf("task %q not found", taskID))
	}
	taskRel, err := s.storageRelative(task.Filename)
	if err != nil {
		return reviewPublishTaskSnapshot{}, err
	}
	taskBytes, _, err := durablefs.ReadFile(s.paths.StorageRoot, taskRel, 1<<30)
	if err != nil {
		return reviewPublishTaskSnapshot{}, reviewInputError("read reviewed task", err)
	}
	taskFrontmatter, _, err := parseFrontmatter[TaskFrontmatter](taskBytes)
	if err != nil {
		return reviewPublishTaskSnapshot{}, WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("parse reviewed task: %w", err))
	}
	if taskFrontmatter.ID != taskID {
		return reviewPublishTaskSnapshot{}, WithMachineErrorCode(MachineCodeWriteConflict, fmt.Errorf("reviewed task identity changed while reading"))
	}
	specPath, _, err := parseSpecRef(taskFrontmatter.SpecRef)
	if err != nil {
		return reviewPublishTaskSnapshot{}, WithMachineErrorCode(MachineCodeRepositoryInvalid, err)
	}
	specFile, err := s.paths.physicalSpecPath(specPath)
	if err != nil {
		return reviewPublishTaskSnapshot{}, err
	}
	specRel, err := s.storageRelative(specFile)
	if err != nil {
		return reviewPublishTaskSnapshot{}, err
	}
	specBytes, _, err := durablefs.ReadFile(s.paths.StorageRoot, specRel, 1<<30)
	if err != nil {
		return reviewPublishTaskSnapshot{}, reviewInputError("read reviewed spec", err)
	}
	return reviewPublishTaskSnapshot{task: task, taskBytes: taskBytes, specFile: specFile, specBytes: specBytes}, nil
}

func (s *Service) specReviewPublication(input ReviewPublishInput) (specReviewPublication, error) {
	var out specReviewPublication
	if input.Spec == "" || input.Proposal == "" || input.Destination == "" {
		return out, invalidArgumentsf("spec review publication requires spec, proposal, and destination")
	}
	if input.TaskID != "" || input.ExpectTaskSHA256 != "" || input.TaskFlagSet || input.ExpectTaskSHA256FlagSet {
		return out, invalidArgumentsf("spec review publication does not accept task flags")
	}
	if !reviewDigest.MatchString(input.ExpectSpecSHA256) {
		return out, WithMachineErrorCode(MachineCodeInvalidDigest, fmt.Errorf("expected spec digest must be lower-case 64-hex"))
	}
	version, specPath, specFile, err := s.reviewSpecPath(input.Spec)
	if err != nil {
		return out, err
	}
	proposal, err := s.reviewProposalPath(input.Proposal, reviewdir.TypeSpec)
	if err != nil {
		return out, err
	}
	if err := s.requireTransientProposal(proposal); err != nil {
		return out, err
	}
	files, err := s.specReviewProposalFiles(proposal)
	if err != nil {
		return out, err
	}
	bundle, err := decodeSpecReviewProposalBundle(files)
	if err != nil {
		return out, WithMachineErrorCode(MachineCodeInvalidProposal, err)
	}
	bindings := make([]ReviewPromptBinding, len(bundle.Lenses))
	for i, lens := range bundle.Lenses {
		bindings[i] = lens.Binding
	}
	prompts, err := s.resolveReviewPromptBindings(bindings)
	if err != nil {
		return out, err
	}
	destination := path.Clean(input.Destination)
	if destination != input.Destination || destination != path.Join(s.paths.LogicalPlanningDir, "reviews", "spec", version, bundle.Manifest.SessionID) {
		return out, WithMachineErrorCode(MachineCodeInvalidProposal, fmt.Errorf("spec review destination does not match spec version and session identity"))
	}
	if path.Base(proposal) != bundle.Manifest.SessionID {
		return out, WithMachineErrorCode(MachineCodeInvalidProposal, fmt.Errorf("spec review proposal does not match session identity"))
	}
	destinationTree, err := durablefs.ObserveTree(s.paths.StorageRoot, destination)
	if err != nil {
		return out, reviewInputError("inspect spec review destination", err)
	}
	if destinationTree.Present {
		return out, WithMachineErrorCode(MachineCodeDestinationExists, fmt.Errorf("spec review destination already exists"))
	}
	specRel, err := s.storageRelative(specFile)
	if err != nil {
		return out, err
	}
	spec, _, err := durablefs.ReadFile(s.paths.StorageRoot, specRel, 1<<30)
	if err != nil {
		return out, reviewInputError("read reviewed spec", err)
	}
	config, err := s.reviewPublishConfig()
	if err != nil {
		return out, err
	}
	out = specReviewPublication{proposal: proposal, destination: destination, config: config, spec: spec, specPath: specPath, specSHA256: digestRaw(spec), bundle: bundle, prompts: prompts}
	if out.specSHA256 != input.ExpectSpecSHA256 || bundle.Manifest.SpecPath != specPath || bundle.Manifest.SpecSHA256 != out.specSHA256 {
		return specReviewPublication{}, WithMachineErrorCode(MachineCodeSourceChanged, fmt.Errorf("spec review bindings do not match current spec snapshot"))
	}
	if err := validateSpecReviewReferences(bundle, specPath, spec); err != nil {
		return specReviewPublication{}, WithMachineErrorCode(MachineCodeInvalidProposal, err)
	}
	return out, nil
}

func validateSpecReviewReferences(bundle SpecReviewBundle, specPath string, spec []byte) error {
	anchors := collectHeadingAnchors(string(spec))
	for _, disposition := range bundle.Manifest.Dispositions {
		if disposition.Disposition != "accepted" {
			continue
		}
		pathPart, anchor, err := parseSpecRef(*disposition.ResultingSpecRef)
		if err != nil || filepath.ToSlash(pathPart) != specPath {
			return fmt.Errorf("accepted finding %q has no live resulting_spec_ref in the selected spec", disposition.FindingID)
		}
		if _, ok := anchors[anchor]; !ok {
			return fmt.Errorf("accepted finding %q resulting_spec_ref names no selected spec heading", disposition.FindingID)
		}
	}
	return nil
}

func (s *Service) reviewSpecPath(value string) (version, logical, physical string, err error) {
	if specVersionPattern.MatchString(value) {
		version = value
		logical = path.Join(s.paths.LogicalSpecsDir, version+".md")
	} else {
		if filepath.IsAbs(value) || filepath.ToSlash(value) != value || path.Clean(value) != value || path.Dir(value) != s.paths.LogicalSpecsDir {
			return "", "", "", invalidArgumentsf("spec must be a version or canonical path directly beneath %q", s.paths.LogicalSpecsDir)
		}
		version = strings.TrimSuffix(path.Base(value), ".md")
		if !specVersionPattern.MatchString(version) {
			return "", "", "", invalidArgumentsf("spec must be a version or canonical versioned spec path")
		}
		logical = value
	}
	physical, err = s.paths.physicalSpecPath(logical)
	if err != nil {
		return "", "", "", err
	}
	return version, logical, physical, nil
}

func (s *Service) specReviewProposalFiles(proposal string) (map[string][]byte, error) {
	tree, err := durablefs.ObserveTree(s.paths.RepoRoot, proposal)
	if err != nil || !tree.Present || len(tree.Entries) < 5 {
		return nil, reviewInputError("inspect spec review proposal", err)
	}
	files := make(map[string][]byte, len(tree.Entries))
	for _, entry := range tree.Entries {
		if entry.Directory {
			return nil, reviewInputError("inspect spec review proposal", nil)
		}
		content, _, err := durablefs.ReadFile(s.paths.RepoRoot, path.Join(proposal, entry.Path), reviewFileLimit)
		if err != nil {
			return nil, reviewInputError("read spec review proposal", err)
		}
		files[entry.Path] = content
	}
	return files, nil
}

func (s *Service) publishDecompositionReview(input ReviewPublishInput) (ReviewPublishResult, error) {
	candidate, err := s.decompositionReviewPublication(input)
	if err != nil {
		return ReviewPublishResult{}, err
	}
	if input.DryRun {
		return candidate.result(false), nil
	}
	if err := s.requireCurrentLayout("review publish"); err != nil {
		return ReviewPublishResult{}, err
	}
	own, err := acquireMutationLock(context.Background(), repolock.Request{
		Repository: s.paths.LockRepository(),
		Command:    "review publish",
		Capability: repolock.Capability{Commands: []string{"review publish"}},
	})
	if err != nil {
		return ReviewPublishResult{}, writerLockError(err)
	}
	defer func() { _ = own.Release() }()
	if err := s.validateWriterStorage(); err != nil {
		return ReviewPublishResult{}, err
	}
	candidate, err = s.decompositionReviewPublication(input)
	if err != nil {
		return ReviewPublishResult{}, err
	}
	parents, err := s.ensureReviewParent(own, candidate.destination)
	if err != nil {
		return ReviewPublishResult{}, reviewPublishError(err)
	}
	if testHookAfterReviewParent != nil {
		testHookAfterReviewParent()
	}
	request := reviewdir.Request{
		Type:        reviewdir.TypeDecomposition,
		ReviewsRoot: path.Join(s.paths.LogicalPlanningDir, "reviews"),
		Destination: candidate.destination,
		Files:       candidate.files(),
		Validate: func(_ reviewdir.Type, files []reviewdir.File) error {
			current, err := s.decompositionReviewPublication(input)
			if err != nil {
				return err
			}
			if !sameDecompositionReviewPublication(candidate, current) || !sameReviewFiles(files, candidate.files()) {
				return WithMachineErrorCode(MachineCodeWriteConflict, fmt.Errorf("review publication inputs changed before commit"))
			}
			return nil
		},
		ValidateCommit: func() error {
			if testHookBeforeDecompositionReviewCommit != nil {
				testHookBeforeDecompositionReviewCommit()
			}
			current, err := s.decompositionReviewPublication(input)
			if err != nil {
				return err
			}
			if !sameDecompositionReviewPublication(candidate, current) {
				return WithMachineErrorCode(MachineCodeWriteConflict, fmt.Errorf("review publication inputs changed before commit"))
			}
			return nil
		},
	}
	if _, err := reviewdir.Publish(context.Background(), own, request); err != nil {
		err = errors.Join(err, s.removeReviewParents(own, parents))
		return ReviewPublishResult{}, reviewPublishError(err)
	}
	return candidate.result(true), nil
}

func (s *Service) decompositionReviewPublication(input ReviewPublishInput) (decompositionReviewPublication, error) {
	var out decompositionReviewPublication
	if input.Spec == "" || input.Proposal == "" || input.Destination == "" || input.SpecReview == "" {
		return out, invalidArgumentsf("decomposition review publication requires spec, spec-review, proposal, and destination")
	}
	if !reviewDigest.MatchString(input.ExpectSpecSHA256) || !reviewDigest.MatchString(input.ExpectSpecReviewSHA256) {
		return out, WithMachineErrorCode(MachineCodeInvalidDigest, fmt.Errorf("expected spec and spec-review digests must be lower-case 64-hex"))
	}
	proposal, err := s.reviewProposalPath(input.Proposal, reviewdir.TypeDecomposition)
	if err != nil {
		return out, err
	}
	if err := s.requireTransientProposal(proposal); err != nil {
		return out, err
	}
	files, err := s.reviewPublishDecompositionFiles(proposal)
	if err != nil {
		return out, err
	}
	version, specPath, specFile, err := s.reviewSpecPath(input.Spec)
	if err != nil {
		return out, err
	}
	specRel, err := s.storageRelative(specFile)
	if err != nil {
		return out, err
	}
	spec, _, err := durablefs.ReadFile(s.paths.StorageRoot, specRel, 1<<30)
	if err != nil {
		return out, reviewInputError("read selected spec", err)
	}
	specReviewFiles, err := s.readDecompositionSpecReview(input.SpecReview, version)
	if err != nil {
		return out, err
	}
	tasks, err := s.loadTasks()
	if err != nil {
		return out, err
	}
	taskIDs := make(map[string]struct{}, len(tasks))
	for _, task := range tasks {
		taskIDs[task.Frontmatter.ID] = struct{}{}
	}
	subjects := DecompositionSubjects{
		SpecPath: specPath, Spec: spec, SpecReviewManifestPath: input.SpecReview, SpecReviewFiles: specReviewFiles, TaskIDs: taskIDs,
	}
	bundle, err := DecodeDecompositionBundle(files, subjects)
	if err != nil {
		return out, s.explainConvertedSpecReview(files, subjects, WithMachineErrorCode(MachineCodeInvalidProposal, err))
	}
	bindings := make([]ReviewPromptBinding, len(bundle.Reviews))
	for i, review := range bundle.Reviews {
		bindings[i] = review.Binding
	}
	prompts, err := s.resolveReviewPromptBindings(bindings)
	if err != nil {
		return out, err
	}
	destination := path.Clean(input.Destination)
	if destination != input.Destination || destination != path.Join(s.paths.LogicalPlanningDir, "reviews", "decomposition", version, bundle.Manifest.SessionID) {
		return out, WithMachineErrorCode(MachineCodeInvalidProposal, fmt.Errorf("decomposition review destination does not match spec version and session identity"))
	}
	if path.Base(proposal) != bundle.Manifest.SessionID {
		return out, WithMachineErrorCode(MachineCodeInvalidProposal, fmt.Errorf("decomposition review proposal does not match session identity"))
	}
	destinationTree, err := durablefs.ObserveTree(s.paths.StorageRoot, destination)
	if err != nil {
		return out, reviewInputError("inspect decomposition review destination", err)
	}
	if destinationTree.Present {
		return out, WithMachineErrorCode(MachineCodeDestinationExists, fmt.Errorf("decomposition review destination already exists"))
	}
	config, err := s.reviewPublishConfig()
	if err != nil {
		return out, err
	}
	out = decompositionReviewPublication{
		proposal: proposal, destination: destination, specPath: specPath, specReviewPath: input.SpecReview,
		config: config, spec: spec, specReview: specReviewFiles["manifest.json"], specSHA256: digestRaw(spec), specReviewSHA256: digestRaw(specReviewFiles["manifest.json"]), bundle: bundle, prompts: prompts,
	}
	if out.specSHA256 != input.ExpectSpecSHA256 || out.specReviewSHA256 != input.ExpectSpecReviewSHA256 {
		return decompositionReviewPublication{}, WithMachineErrorCode(MachineCodeSourceChanged, fmt.Errorf("decomposition review bindings do not match current spec and spec-review snapshots"))
	}
	return out, nil
}

// reviewPublishDecompositionFiles reads a flat decomposition proposal; any
// subdirectory makes the proposal malformed.
func (s *Service) reviewPublishDecompositionFiles(proposal string) (map[string][]byte, error) {
	tree, err := durablefs.ObserveTree(s.paths.RepoRoot, proposal)
	if err != nil || !tree.Present {
		return nil, reviewInputError("inspect decomposition review proposal", err)
	}
	files := make(map[string][]byte, len(tree.Entries))
	for _, entry := range tree.Entries {
		if entry.Directory {
			return nil, reviewInputError("inspect decomposition review proposal", nil)
		}
		data, _, err := durablefs.ReadFile(s.paths.RepoRoot, path.Join(proposal, entry.Path), reviewFileLimit)
		if err != nil {
			return nil, reviewInputError("read decomposition review proposal", err)
		}
		files[entry.Path] = data
	}
	return files, nil
}

func (s *Service) readDecompositionSpecReview(specReview, version string) (map[string][]byte, error) {
	if filepath.IsAbs(specReview) || filepath.ToSlash(specReview) != specReview || path.Clean(specReview) != specReview {
		return nil, invalidArgumentsf("spec-review must be a canonical repository-relative path")
	}
	prefix := path.Join(s.paths.LogicalPlanningDir, "reviews", "spec", version) + "/"
	rel := strings.TrimPrefix(specReview, prefix)
	if rel == specReview || path.Base(specReview) != "manifest.json" || strings.Count(rel, "/") != 1 || !isPortableReviewKey(path.Dir(rel)) {
		return nil, WithMachineErrorCode(MachineCodeInvalidProposal, fmt.Errorf("spec-review is not a final manifest for selected spec version"))
	}
	files, present, err := s.readReviewDirectory(path.Dir(specReview), "post-spec review bundle")
	if err == nil && !present {
		return nil, reviewInputError("inspect post-spec review bundle", nil)
	}
	return files, err
}

// readReviewDirectory reads every file of one flat published review directory,
// named by its logical path, from the active storage.
func (s *Service) readReviewDirectory(logical, label string) (map[string][]byte, bool, error) {
	physical, err := s.paths.physicalManagedPath(logical)
	if err != nil {
		return nil, false, err
	}
	storageRel, err := s.storageRelative(physical)
	if err != nil {
		return nil, false, err
	}
	tree, err := durablefs.ObserveTree(s.paths.StorageRoot, storageRel)
	if err != nil {
		return nil, false, reviewInputError("inspect "+label, err)
	}
	files := make(map[string][]byte, len(tree.Entries))
	for _, entry := range tree.Entries {
		if entry.Directory {
			return nil, false, reviewInputError("inspect "+label, nil)
		}
		data, _, err := durablefs.ReadFile(s.paths.StorageRoot, path.Join(storageRel, entry.Path), reviewFileLimit)
		if err != nil {
			return nil, false, reviewInputError("read "+label, err)
		}
		files[entry.Path] = data
	}
	return files, tree.Present, nil
}

func (p decompositionReviewPublication) files() []reviewdir.File {
	names := []string{"draft.json", "trace.json", "review-1.json"}
	if _, ok := p.bundle.Raw["review-2.json"]; ok {
		names = append(names, "review-2.json")
	}
	names = append(names, "manifest.json")
	files := make([]reviewdir.File, 0, len(names))
	for _, name := range names {
		files = append(files, reviewdir.File{Name: name, Content: p.bundle.Raw[name]})
	}
	return files
}

func (p decompositionReviewPublication) result(applied bool) ReviewPublishResult {
	files := p.files()
	resultFiles := make([]ReviewPublishFile, len(files))
	for i, file := range files {
		resultFiles[i] = ReviewPublishFile{Source: path.Join(p.proposal, file.Name), Destination: path.Join(p.destination, file.Name), SHA256: digestRaw(file.Content)}
	}
	return ReviewPublishResult{Type: string(reviewdir.TypeDecomposition), Applied: applied, Proposal: p.proposal, Destination: p.destination,
		Files: resultFiles, Subjects: []ReviewPublishSubject{{Path: p.specPath, SHA256: p.specSHA256}, {Path: p.specReviewPath, SHA256: p.specReviewSHA256}},
		Transaction: nil}
}

func sameDecompositionReviewPublication(a, b decompositionReviewPublication) bool {
	if a.proposal != b.proposal || a.destination != b.destination || a.specPath != b.specPath || a.specReviewPath != b.specReviewPath || a.specSHA256 != b.specSHA256 || a.specReviewSHA256 != b.specReviewSHA256 || !bytes.Equal(a.config, b.config) || !bytes.Equal(a.spec, b.spec) || !bytes.Equal(a.specReview, b.specReview) || !sameReviewPromptSnapshots(a.prompts, b.prompts) || len(a.bundle.Raw) != len(b.bundle.Raw) {
		return false
	}
	for name, raw := range a.bundle.Raw {
		if !bytes.Equal(raw, b.bundle.Raw[name]) {
			return false
		}
	}
	return true
}

func (s *Service) reviewProposalPath(proposal string, reviewType reviewdir.Type) (string, error) {
	if filepath.IsAbs(proposal) || filepath.ToSlash(proposal) != proposal || path.Clean(proposal) != proposal {
		return "", invalidArgumentsf("proposal must be a canonical repository-relative path")
	}
	artifacts := filepath.ToSlash(relPath(s.paths.RepoRoot, s.paths.ArtifactsDir))
	prefix := path.Join(artifacts, "review-proposals", string(reviewType)) + "/"
	if !strings.HasPrefix(proposal, prefix) || !isPortableReviewKey(path.Base(proposal)) || strings.Count(strings.TrimPrefix(proposal, prefix), "/") != 0 {
		return "", WithMachineErrorCode(MachineCodeInvalidProposal, fmt.Errorf("proposal is outside the %s review proposal root", reviewType))
	}
	return proposal, nil
}

func (s *Service) requireTransientProposal(proposal string) error {
	if s.paths.WorktreeRoot == "" {
		return nil
	}
	if _, err := gitCommand(s.paths.WorktreeRoot, "check-ignore", "-q", "--no-index", proposal); err != nil {
		return WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("review proposal %q is not effectively ignored", proposal))
	}
	if output, err := gitCommand(s.paths.WorktreeRoot, "ls-files", "--error-unmatch", "--", proposal); err == nil && strings.TrimSpace(output) != "" {
		return WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("Git tracks review proposal %q", proposal))
	}
	if _, err := gitCommand(s.paths.WorktreeRoot, "diff", "--cached", "--quiet", "--", proposal); err != nil {
		return WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("Git index contains review proposal %q", proposal))
	}
	return nil
}

func (s *Service) storageRelative(physical string) (string, error) {
	rel, err := filepath.Rel(s.paths.StorageRoot, physical)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("managed path is outside active storage"))
	}
	return filepath.ToSlash(rel), nil
}

func (p taskReviewPublication) result(applied bool) ReviewPublishResult {
	return ReviewPublishResult{Type: "task", Applied: applied, Proposal: p.proposal, Destination: p.destination,
		Files:       []ReviewPublishFile{{Source: path.Join(p.proposal, "review.json"), Destination: path.Join(p.destination, "review.json"), SHA256: digestRaw(p.proposalFile)}},
		Subjects:    []ReviewPublishSubject{{Path: p.taskPath, SHA256: p.taskSHA256}, {Path: p.specPath, SHA256: p.specSHA256}},
		Transaction: nil}
}

func sameTaskReviewPublication(a, b taskReviewPublication) bool {
	return a.proposal == b.proposal && a.destination == b.destination && a.taskPath == b.taskPath && a.specPath == b.specPath && a.taskSHA256 == b.taskSHA256 && a.specSHA256 == b.specSHA256 && bytes.Equal(a.proposalFile, b.proposalFile) && bytes.Equal(a.config, b.config) && bytes.Equal(a.task, b.task) && bytes.Equal(a.spec, b.spec) && sameReviewPromptSnapshots([]reviewPromptSnapshot{a.prompt}, []reviewPromptSnapshot{b.prompt})
}

// files lists one schema-2 history bundle: every declared round's lens
// observations in declaration order, then the manifest that binds them.
func (p specReviewPublication) files() []reviewdir.File {
	if p.bundle.Manifest.SchemaVersion != 2 {
		return nil
	}
	files := make([]reviewdir.File, 0, len(p.bundle.Raw))
	for _, round := range p.bundle.Manifest.Rounds {
		for _, entry := range round.Lenses {
			files = append(files, reviewdir.File{Name: entry.Path, Content: p.bundle.Raw[entry.Path]})
		}
	}
	return append(files, reviewdir.File{Name: "manifest.json", Content: p.bundle.Raw["manifest.json"]})
}

func (p specReviewPublication) result(applied bool) ReviewPublishResult {
	files := p.files()
	result := ReviewPublishResult{Type: "spec", Applied: applied, Proposal: p.proposal, Destination: p.destination,
		Files: make([]ReviewPublishFile, len(files)), Subjects: []ReviewPublishSubject{{Path: p.specPath, SHA256: p.specSHA256}},
		Transaction: nil}
	for i, file := range files {
		result.Files[i] = ReviewPublishFile{Source: path.Join(p.proposal, file.Name), Destination: path.Join(p.destination, file.Name), SHA256: digestRaw(file.Content)}
	}
	return result
}

func sameSpecReviewPublication(a, b specReviewPublication) bool {
	if a.proposal != b.proposal || a.destination != b.destination || a.specPath != b.specPath || a.specSHA256 != b.specSHA256 || !bytes.Equal(a.config, b.config) || !bytes.Equal(a.spec, b.spec) || !sameReviewPromptSnapshots(a.prompts, b.prompts) {
		return false
	}
	return sameReviewFiles(a.files(), b.files())
}

func sameReviewFiles(a, b []reviewdir.File) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name || string(a[i].Content) != string(b[i].Content) {
			return false
		}
	}
	return true
}

func (s *Service) resolveReviewPromptBindings(bindings []ReviewPromptBinding) ([]reviewPromptSnapshot, error) {
	result := make([]reviewPromptSnapshot, len(bindings))
	for i, binding := range bindings {
		prompt, err := s.resolveReviewPromptBinding(binding)
		if err != nil {
			return nil, err
		}
		result[i] = prompt
	}
	return result, nil
}

func (s *Service) resolveReviewPromptBinding(binding ReviewPromptBinding) (reviewPromptSnapshot, error) {
	if !isReviewPromptID(binding.PromptID) || binding.PromptContractVersion == "" {
		return reviewPromptSnapshot{}, WithMachineErrorCode(MachineCodeInvalidProposal, fmt.Errorf("review artifact has an unregistered prompt role"))
	}
	definition, err := promptDefinitionFor(binding.PromptID, binding.PromptContractVersion)
	if err != nil {
		return reviewPromptSnapshot{}, WithMachineErrorCode(MachineCodeInvalidProposal, err)
	}
	resolved, err := s.promptShowSnapshot(definition, false)
	if err != nil {
		return reviewPromptSnapshot{}, err
	}
	prompt := reviewPromptSnapshot{source: resolved.Source, template: []byte(resolved.Content)}
	if binding.PromptSource != prompt.source || binding.PromptTemplateSHA256 != promptDigest(prompt.template) {
		return reviewPromptSnapshot{}, WithMachineErrorCode(MachineCodeSourceChanged, fmt.Errorf("review prompt binding does not match current resolved template"))
	}
	return prompt, nil
}

func isReviewPromptID(id string) bool {
	switch id {
	case "task-review", "spec-consistency", "spec-gaps", "spec-additions", "spec-adversarial", "task-decomposition-adversarial", "workflow-adversarial":
		return true
	default:
		return false
	}
}

func sameReviewPromptSnapshots(a, b []reviewPromptSnapshot) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].source != b[i].source || !bytes.Equal(a[i].template, b[i].template) {
			return false
		}
	}
	return true
}

func reviewInputError(action string, err error) error {
	code := MachineCodeInvalidProposal
	if errors.Is(err, durablefs.ErrAlias) || errors.Is(err, durablefs.ErrInvalidPath) || errors.Is(err, durablefs.ErrNotRegular) {
		code = MachineCodePathBlocked
	}
	if err == nil {
		return WithMachineErrorCode(code, fmt.Errorf("%s: proposal inventory is invalid", action))
	}
	return WithMachineErrorCode(code, fmt.Errorf("%s: %w", action, fsCause(err)))
}

func reviewPublishError(err error) error {
	if failure := MachineFailureFor(err); failure.Code != MachineCodeRepositoryInvalid {
		return err
	}
	var code string
	switch {
	case errors.Is(err, os.ErrExist):
		code = MachineCodeDestinationExists
	case errors.Is(err, durablefs.ErrAlias), errors.Is(err, durablefs.ErrInvalidPath), errors.Is(err, durablefs.ErrNotRegular):
		code = MachineCodePathBlocked
	case errors.Is(err, durablefs.ErrConflict):
		code = MachineCodeWriteConflict
	default:
		return err
	}
	return WithMachineErrorCode(code, err)
}
