package taskrail

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// planUnmarked decides what init does without a marker. A plan is adopted at the
// layout of its state: marker only, nothing else touched. Directories with files of
// the user propose a retrofit. Everything else gets a fresh layout, also where an
// earlier init was interrupted: it publishes the marker last, so what it leaves is
// its own starter files, which are kept, and empty directories (T-594).
//
// Fresh creation and adoption apply unconditionally, as they always have: there
// is nothing pre-existing for a dry run to protect.
//
// An absent marker records no prior layout version, which the contract reports as
// version 0 rather than as the version init is moving to.
func (s *Service) planUnmarked(apply bool) (initPlan, error) {
	marker, found, err := s.unmarkedPlan()
	if err != nil {
		return initPlan{}, err
	}
	if found {
		return withMarkerBytes(initPlan{
			outcome:      InitAdopted,
			marker:       marker,
			configAction: configActionCreate,
			writesMarker: true,
			applied:      true,
		})
	}
	if slices.ContainsFunc(retrofitCandidates, func(c retrofitCandidate) bool {
		dir := filepath.Join(s.paths.RepoRoot, c.dir)
		return dirExists(dir) && s.holdsUserFiles(dir)
	}) {
		return withMarkerBytes(initPlan{
			outcome:       pickOutcome(apply, InitRetrofitApplied, InitRetrofitPreview),
			marker:        currentLayoutConfig(),
			configAction:  configActionCreate,
			createsLayout: true,
			scaffolds:     apply,
			writesMarker:  apply,
			validates:     apply,
			applied:       apply,
			mapping:       s.detectRetrofit(),
		})
	}
	return withMarkerBytes(initPlan{
		outcome:       InitCreated,
		marker:        currentLayoutConfig(),
		configAction:  configActionCreate,
		createsLayout: true,
		scaffolds:     true,
		writesMarker:  true,
		applied:       true,
	})
}

// unmarkedPlan returns the marker that fits an existing plan. The starter state of an
// interrupted init is not a plan yet.
func (s *Service) unmarkedPlan() (LayoutConfig, bool, error) {
	statePath := s.paths.logicalManagedPath(s.paths.StateFile)
	data, err := readInitFile(s.paths.StateFile)
	if err != nil {
		return LayoutConfig{}, false, fmt.Errorf("inspect %s: %w", statePath, fsCause(err))
	}
	if data == nil {
		return LayoutConfig{}, false, s.refuseTasksWithoutState()
	}
	state, _, err := parseFrontmatter[StateFrontmatter](data)
	if err != nil || !knownStateSchema(state.SchemaVersion) {
		return LayoutConfig{}, false, WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf(
			"%s is not a Taskrail state file; restore it, for example from Git, or move it away, and run taskrail init again", statePath))
	}
	if state.SchemaVersion == stateSchemaVersionLayout1 {
		return defaultLayoutConfig(), true, nil
	}
	return currentLayoutConfig(), !isStarterState(data, s.paths.LogicalSpecsDir), nil
}

// refuseTasksWithoutState stops where a plan lost its state, or where the files were
// never Taskrail's: a starter state would hide the loss.
func (s *Service) refuseTasksWithoutState() error {
	entries, err := os.ReadDir(s.paths.TasksDir)
	if err != nil && !pathAbsent(s.paths.TasksDir) {
		return fmt.Errorf("read tasks: %w", fsCause(err))
	}
	if !slices.ContainsFunc(entries, func(entry os.DirEntry) bool {
		return !entry.IsDir() && filepath.Ext(entry.Name()) == ".md"
	}) {
		return nil
	}
	return WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf(
		"%s holds task files, but %s is missing; restore it, for example from Git, and run taskrail init again; if it is lost, taskrail retrofit previews a new one; if these files are not Taskrail tasks, move them away first",
		s.paths.logicalManagedPath(s.paths.TasksDir), s.paths.logicalManagedPath(s.paths.StateFile)))
}

// holdsUserFiles reports whether root holds anything but what init itself writes there.
// What cannot be read counts, because the preview of a retrofit is the safe answer.
// init creates the planning directory first: starter specs without it can belong to a
// plan in a directory that only a lost marker named.
func (s *Service) holdsUserFiles(root string) bool {
	if !exists(root) {
		return false
	}
	starters := map[string]string{}
	if exists(s.paths.PlanningDir) {
		for _, file := range s.layoutFiles() {
			if file.starter != nil {
				starters[file.physical] = file.starter()
			}
		}
	}
	return filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		// repotx stages a file as .<name>.repotx-*, which a killed init leaves (T-597).
		if err != nil || entry.IsDir() || (strings.HasPrefix(entry.Name(), ".") && strings.Contains(entry.Name(), ".repotx-")) {
			return err
		}
		data, err := readInitFile(name)
		if err != nil {
			return err
		}
		starter, known := starters[name]
		if (known && string(withLF(data)) == starter) || (name == s.paths.StateFile && isStarterState(data, s.paths.LogicalSpecsDir)) {
			return nil
		}
		return errors.New("not a starter file")
	}) != nil
}

// isStarterState reports whether data is the state of a new plan, written at any time.
func isStarterState(data []byte, specsDir string) bool {
	state, _, err := parseFrontmatter[StateFrontmatter](data)
	if err != nil {
		return false
	}
	updated, err := time.Parse(time.RFC3339, state.UpdatedAt)
	if err != nil {
		return false
	}
	starter, err := marshalStateAtSchema(state.SchemaVersion, starterState(updated, state.SchemaVersion, specsDir))
	return err == nil && bytes.Equal(withLF(data), starter)
}

// refuseLayoutGaps stops init and retrofit before they report success for a project
// that lacks files of its layout, or whose state belongs to another one (T-594). Other
// findings of validate do not stop them, because an old plan can have some.
func (s *Service) refuseLayoutGaps(candidate *Service) error {
	refuse := func(gap, step string) error {
		return WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("the project would be invalid: %s; %s", gap, step))
	}
	marked := exists(s.paths.ConfigFile)
	statePath := candidate.reportedStatePath()
	state, err := candidate.loadState()
	if !marked && ((err != nil && fileExists(candidate.paths.StateFile)) || (err == nil && !knownStateSchema(state.Frontmatter.SchemaVersion))) {
		return refuse(statePath+" is not a Taskrail state file", "restore it, for example from Git, or move it away")
	}
	var missing []string
	for _, violation := range candidate.layoutViolations() {
		if violation.Code == MachineCodeNotInitialized {
			missing = append(missing, violation.Message)
		}
	}
	if err == nil {
		if gap, step := s.otherLayoutGap(candidate, state.Frontmatter, marked); gap != "" {
			return refuse(gap, step)
		}
		if spec := state.Frontmatter.ActiveSpecPath; spec == "" {
			missing = append(missing, "missing active spec in "+statePath)
		} else if !fileExists(filepath.Join(candidate.paths.RepoRoot, filepath.FromSlash(spec))) {
			missing = append(missing, "missing active spec "+spec)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return refuse(strings.Join(missing, ", "), "restore what is missing, for example from Git, and run the command again")
}

func knownStateSchema(schema int) bool {
	return schema == stateSchemaVersionLayout1 || schema == stateSchemaVersionLayout2
}

// otherLayoutGap names what in the state does not fit the marker of the candidate, and
// the step that helps. marked tells whether the project already has a marker.
func (s *Service) otherLayoutGap(candidate *Service, state StateFrontmatter, marked bool) (gap, step string) {
	const upgrade = "run taskrail init without --with-skills to preview the upgrade that completes it"
	statePath, layout := candidate.reportedStatePath(), candidate.paths.LayoutVersion
	if want := candidate.stateSchemaVersion(); state.SchemaVersion != want {
		gap = fmt.Sprintf("%s has schema_version %d, but layout_version %d needs %d", statePath, state.SchemaVersion, layout, want)
		switch {
		case !marked:
			return gap, "run taskrail init to adopt this older plan"
		case layout == legacyLayoutVersion:
			return gap, upgrade
		default:
			return gap, fmt.Sprintf("restore %s and %s from the same commit", markerRelPath(), statePath)
		}
	}
	specs, version := candidate.paths.LogicalSpecsDir, state.ActiveSpecVersion
	if state.ActiveSpecPath == "" || path.Dir(state.ActiveSpecPath) == specs {
		return "", ""
	}
	gap = fmt.Sprintf("the active spec %s is not in %s", state.ActiveSpecPath, specs)
	switch {
	case !marked:
		return gap, fmt.Sprintf("restore %s, for example from Git, because it names the directories of the plan; if there never was one, move the spec to %s and correct active_spec_path in %s",
			markerRelPath(), specs, statePath)
	case layout == legacyLayoutVersion:
		return gap, upgrade
	case fileExists(filepath.Join(s.paths.SpecsDir, version+".md")): // the candidate can hold a starter
		return gap, "run taskrail spec activate " + version
	default:
		return gap, fmt.Sprintf("move the spec to %s and run taskrail spec activate %s", specs, version)
	}
}
