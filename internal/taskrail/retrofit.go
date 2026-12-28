package taskrail

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Guided Retrofit Bootstrap Flow (T-035): take an existing repository plus human
// notes and turn them into `specs/`, `planning/tasks/`, and an initial
// `STATE.md`. It composes the pieces already built rather than forking new logic:
// layout detection (T-020) proposes a mapping, structural import (T-033) turns
// the notes into a reviewable planning bootstrap, and the shared dry-run/apply
// primitive (T-018/T-019) scaffolds the layout, writes the marker, and re-runs
// validation. It defaults to a dry run and never overwrites existing files.

// RetrofitInput drives one guided retrofit. NotesPath is an optional human-notes
// markdown file (repo-relative or an absolute path within the repository)
// imported as a planning bootstrap;
// Apply switches from the default dry run to writing the scaffold.
type RetrofitInput struct {
	NotesPath string
	Apply     bool
}

// RetrofitResult reports what the guided retrofit proposed or did. Mapping is the
// detected layout proposal; Bootstrap is the notes-derived planning draft
// (nil when no notes were given), surfaced for review rather than auto-adopted,
// consistent with import's non-authoritative contract. Changes is the human-
// readable diff of what applying would create; Validation is set only after apply.
type RetrofitResult struct {
	Applied    bool              `json:"applied"`
	Mapping    []RetrofitMapping `json:"mapping"`
	Bootstrap  *ImportResult     `json:"bootstrap"`
	Changes    []string          `json:"changes"`
	Validation *ValidationResult `json:"validation"`
}

// Retrofit runs the guided bootstrap flow against an unmarked, non-standard
// repository. It refuses an already-managed repository (one with a marker) so it
// only ever bootstraps, deferring version-aware upgrades to Init. Applying only
// ever creates missing layout content and writes the marker, so human-authored
// files under specs/ and planning/ survive untouched, and the notes file is only
// read.
func (s *Service) Retrofit(input RetrofitInput) (RetrofitResult, error) {
	if filepath.IsAbs(input.NotesPath) {
		input.NotesPath = s.resolveRepoPath(input.NotesPath)
	}
	if err := s.validateRetrofitNotesSource(input.NotesPath); err != nil {
		return RetrofitResult{}, err
	}
	previewSnapshot, err := s.snapshotInitPreview(input.NotesPath)
	if err != nil {
		return RetrofitResult{}, err
	}
	_, hasMarker, err := readMarker(s.paths.RepoRoot)
	if err != nil {
		return RetrofitResult{}, err
	}
	if hasMarker {
		// Retrofit bootstraps an unmanaged repository, so a managed one is a
		// destination that already exists rather than a bad argument.
		return RetrofitResult{}, WithMachineErrorCode(MachineCodeDestinationExists, fmt.Errorf(
			"repository is already Taskrail-managed (%s exists); use `taskrail init`", markerRelPath()))
	}

	if err := s.refuseIgnoredMarker(); err != nil {
		return RetrofitResult{}, err
	}

	bootstrap, err := s.retrofitBootstrap(input.NotesPath)
	if err != nil {
		return RetrofitResult{}, err
	}

	mapping := s.detectRetrofit()
	pending, err := s.pendingLayoutChanges()
	if err != nil {
		return RetrofitResult{}, err
	}
	changes := append(pending, markerWriteChange())

	if !input.Apply {
		// An apply that would refuse has no preview.
		plan, err := retrofitPlan()
		if err != nil {
			return RetrofitResult{}, err
		}
		if _, err := s.buildInitTransaction(plan, InitInput{}, nil); err != nil {
			return RetrofitResult{}, err
		}
		if testHookInitPreviewBuilt != nil {
			testHookInitPreviewBuilt()
		}
		if err := s.recheckInitPreview(previewSnapshot, input.NotesPath); err != nil {
			return RetrofitResult{}, err
		}
		return RetrofitResult{Mapping: mapping, Bootstrap: bootstrap, Changes: changes}, nil
	}
	return s.applyRetrofitTransaction(input)
}

// retrofitPlan publishes the same strict marker a fresh init does. Its rendered bytes
// are also what fixes the layout the scaffolded state is written at.
func retrofitPlan() (initPlan, error) {
	return withMarkerBytes(initPlan{
		marker: currentLayoutConfig(), createsLayout: true, scaffolds: true,
		writesMarker: true, validates: true, applied: true,
	})
}

func (s *Service) validateRetrofitNotesSource(source string) error {
	if strings.TrimSpace(source) == "" {
		return nil
	}
	physical := source
	if !filepath.IsAbs(physical) {
		physical = filepath.Join(s.paths.RepoRoot, physical)
	}
	relative, err := filepath.Rel(s.paths.RepoRoot, filepath.Clean(physical))
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return WithMachineErrorCode(MachineCodePathBlocked,
			fmt.Errorf("retrofit notes source must be within the repository"))
	}
	return nil
}

// markerWriteChange describes writing the current marker, used in dry-run diffs.
func markerWriteChange() string {
	return fmt.Sprintf("write %s (layout_version %d)", markerRelPath(), currentLayoutVersion)
}

// pendingLayoutChanges lists the layout directories and files a layout write would
// create, so a retrofit dry run can report exactly what applying it would add.
// It fails for the same unusable notes destination the apply path refuses:
// previewing a write that could never happen would be a worse answer than
// naming the entry blocking it, and classification itself writes nothing.
func (s *Service) pendingLayoutChanges() ([]string, error) {
	var changes []string
	for _, dir := range []string{s.paths.SpecsDir, s.paths.TasksDir} {
		if !dirExists(dir) {
			changes = append(changes, "create dir "+relPath(s.paths.RepoRoot, dir))
		}
	}
	notesExists, err := classifyNotesDestination(s.paths.RepoRoot, s.paths.PlanningDir)
	if err != nil {
		return nil, err
	}
	for _, file := range s.layoutFiles() {
		exists := fileExists(file.physical)
		if file.kind == writeKindNote {
			exists = notesExists
		}
		if !exists {
			changes = append(changes, "create "+relPath(s.paths.RepoRoot, file.physical))
		}
	}
	ignore, err := s.planArtifactIgnore()
	if err != nil {
		return nil, err
	}
	if ignore.action == writeActionCreate || ignore.action == writeActionRefresh {
		changes = append(changes, artifactsIgnoreChange(ignore.action))
	}
	return changes, nil
}

// artifactsIgnoreChange describes the worktree-root .gitignore step in the
// retrofit dry-run vocabulary, so the preview names the same write the apply
// performs.
func artifactsIgnoreChange(action string) string {
	if action == writeActionCreate {
		return "create " + gitignoreFile + " (Taskrail artifacts ignore)"
	}
	return "update " + gitignoreFile + " (Taskrail artifacts ignore)"
}

// retrofitBootstrap imports the optional notes file into a planning bootstrap
// draft. It reuses the structural import (T-033), so the resulting draft and
// state seed are reviewable proposals a human adopts through the CLI, never
// tracked work the retrofit creates on its own. An empty notes path yields no
// bootstrap.
func (s *Service) retrofitBootstrap(notesPath string) (*ImportResult, error) {
	if strings.TrimSpace(notesPath) == "" {
		return nil, nil
	}
	result, err := s.Import(ImportInput{SourcePath: notesPath, Target: "planning"})
	if err != nil {
		return nil, fmt.Errorf("retrofit bootstrap: %w", err)
	}
	return &result, nil
}
