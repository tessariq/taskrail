package taskrail

import (
	"path/filepath"
	"regexp"

	"github.com/tessariq/taskrail/internal/repotx"
)

// specVersionPattern is the versioned-specs naming convention: a leading "v"
// and a three-part dotted numeric version (for example v0.3.0). ActivateSpec
// resolves such a version to specs/<version>.md; anything else is rejected
// before any write, so a typo never repoints the active spec at a malformed
// target.
var specVersionPattern = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// SpecActivateResult reports the repoint ActivateSpec performed, the validation
// it re-ran afterward, and the coverage of the now-active spec. Coverage is
// informational only — it never affects whether activation succeeds.
//
// PreviousSpecOrphans is the migration callout (T-075): the subset of the
// coverage orphan list whose spec_ref still points at PreviousSpecPath, i.e. the
// tasks the just-completed repoint turned into orphans. It is informational
// only, exactly like Coverage.
type SpecActivateResult struct {
	ActiveSpecVersion   string           `json:"active_spec_version"`
	ActiveSpecPath      string           `json:"active_spec_path"`
	Validation          ValidationResult `json:"validation"`
	Coverage            CoverageReport   `json:"coverage"`
	PreviousSpecPath    NullableString   `json:"previous_spec_path"`
	PreviousSpecOrphans []CoverageOrphan `json:"previous_spec_orphans"`
}

// ActivateSpec repoints STATE.md's active spec to version. It is the sanctioned
// CLI-only writer of active_spec_version/active_spec_path: it validates the
// version against the versioned-specs convention and that specs/<version>.md
// exists, rejecting a bad target with no write. On success it rewrites only
// STATE.md (never task files or task statuses), then re-runs validation and
// returns its result. Besides the repoint, it re-projects only the idle status
// pointers, because the active spec decides which blockers count.
func (s *Service) ActivateSpec(version string) (result SpecActivateResult, err error) {
	if !specVersionPattern.MatchString(version) {
		return SpecActivateResult{}, invalidArgumentsf("invalid spec version %q: expected a versioned name like v0.3.0", version)
	}
	own, release, err := s.beginStructuralWriterWrite(specActivateWriter)
	if err != nil {
		return SpecActivateResult{}, err
	}
	defer func() {
		if releaseErr := release(); releaseErr != nil && err == nil {
			err = releaseErr
		}
	}()
	specFile := filepath.Join(s.paths.SpecsDir, version+".md")
	logicalSpecFile := s.paths.logicalManagedPath(specFile)
	if !fileExists(specFile) {
		return SpecActivateResult{}, invalidArgumentsf("spec file %s does not exist", logicalSpecFile)
	}

	state, tasks, err := s.loadStateAndTasks()
	if err != nil {
		return SpecActivateResult{}, err
	}
	// Capture the outgoing active spec before the repoint: the migration callout
	// lists tasks still pointing at it once the active spec has moved on.
	previousSpecPath := state.Frontmatter.ActiveSpecPath

	state.Frontmatter.ActiveSpecVersion = version
	state.Frontmatter.ActiveSpecPath = logicalSpecFile
	state.Frontmatter.UpdatedAt = timestamp(s.now())
	if state.Frontmatter.CurrentTask == "" {
		reprojectIdlePointers(&state.Frontmatter, tasks)
	}
	state.Body = renderStateBody(state.Frontmatter, tasks)
	stateBytes, err := s.marshalState(state)
	if err != nil {
		return SpecActivateResult{}, err
	}
	coverage, err := s.coverageFor(state, tasks)
	if err != nil {
		return SpecActivateResult{}, err
	}
	validation, err := s.commitStructuralWriter(own, specActivateWriter, state, tasks, []repotx.Candidate{
		managedCandidate(s.reportedStatePath(), s.paths.StateFile, stateBytes),
	}, []repotx.Path{{
		Kind: repotx.Managed, Reported: s.paths.logicalManagedPath(specFile), Physical: specFile,
	}})
	if err != nil {
		return SpecActivateResult{}, err
	}
	return SpecActivateResult{
		ActiveSpecVersion:   version,
		ActiveSpecPath:      state.Frontmatter.ActiveSpecPath,
		Validation:          validation,
		Coverage:            coverage,
		PreviousSpecPath:    NullableString(previousSpecPath),
		PreviousSpecOrphans: orphansPointingAt(coverage.Orphans, previousSpecPath),
	}, nil
}

// orphansPointingAt filters the shared coverage orphan list to those whose
// spec_ref resolves to specPath, reusing the T-059 orphan computation rather
// than re-deriving it. A malformed spec_ref never reaches the orphan list, so
// the parse failure is skipped defensively.
func orphansPointingAt(orphans []CoverageOrphan, specPath string) []CoverageOrphan {
	cleaned := filepath.Clean(specPath)
	matched := make([]CoverageOrphan, 0)
	for _, o := range orphans {
		path, _, err := parseSpecRef(o.SpecRef)
		if err != nil {
			continue
		}
		if filepath.Clean(path) == cleaned {
			matched = append(matched, o)
		}
	}
	return matched
}
