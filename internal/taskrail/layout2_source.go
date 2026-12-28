package taskrail

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// layout2ReadSourceMarker reads the layout-1 marker a migration starts from and
// refuses configured directories that escape the repository root.
func layout2ReadSourceMarker(root string) (Layout2Config, error) {
	markerData, err := os.ReadFile(markerPath(root))
	if err != nil {
		return Layout2Config{}, fmt.Errorf("read layout marker: %w", fsCause(err))
	}
	sourceMarker, err := decodeLayoutMarkerStrict(markerData)
	if err != nil {
		return Layout2Config{}, err
	}
	if sourceMarker.LayoutVersion != 1 {
		return Layout2Config{}, fmt.Errorf("layout 2 migration candidate requires layout 1 input")
	}
	for field, dir := range map[string]string{"specs_dir": sourceMarker.SpecsDir, "planning_dir": sourceMarker.PlanningDir} {
		if err := ensureWithinRoot(root, field, dir); err != nil {
			return Layout2Config{}, err
		}
	}
	return sourceMarker, nil
}

// layout2SourceState is the state an upgrade starts from. absent means that there is
// none, and specs holds the starter specs that the project lacks.
type layout2SourceState struct {
	state  decodedMigrationState
	absent bool
	specs  map[string][]byte
}

// layout2ReadSourceState requires the active spec to exist inside the repository root.
// Earlier builds could leave a project with only its marker, or with the untouched
// starter state (T-594). It holds no work, so the upgrade completes it. Next to tasks,
// a missing state file is lost work instead.
func layout2ReadSourceState(root string, paths Paths, hasTasks bool) (layout2SourceState, error) {
	data, err := os.ReadFile(paths.StateFile)
	source := layout2SourceState{absent: err != nil && pathAbsent(paths.StateFile)}
	if source.absent && !hasTasks {
		schema := stateSchemaForLayout(layout2Version)
		data, err = marshalStateAtSchema(schema, starterState(time.Now(), schema, paths.LogicalSpecsDir))
	}
	if err != nil {
		return source, fmt.Errorf("read state %s: %w", relPath(root, paths.StateFile), fsCause(err))
	}
	if source.state, _, err = decodeStateStrict(data); err != nil {
		return source, err
	}
	source.specs = missingStarterSpecs(paths, isStarterState(data, paths.LogicalSpecsDir))
	activeSpec := source.state.Frontmatter.ActiveSpecPath
	if name := source.state.Frontmatter.ActiveSpecVersion + ".md"; activeSpec == path.Join(defaultSpecsDir, name) &&
		fileExists(filepath.Join(paths.SpecsDir, name)) {
		// Up to T-594, init wrote the default directory also where specs_dir names another.
		activeSpec = path.Join(paths.LogicalSpecsDir, name)
		source.state.Frontmatter.ActiveSpecPath = activeSpec
	}
	if err := ensureWithinRoot(root, "active_spec_path", filepath.FromSlash(activeSpec)); err != nil {
		return source, err
	}
	if source.specs[activeSpec] == nil && !fileExists(filepath.Join(root, filepath.FromSlash(activeSpec))) {
		return source, explainPlanLink(root, filepath.Join(root, filepath.FromSlash(activeSpec)),
			fmt.Errorf("state active_spec_path does not exist: %s", activeSpec))
	}
	return source, nil
}

// missingStarterSpecs returns the absent starter specs by logical path. Every project
// needs the README, but a missing spec is replaced only in one that is still unused.
func missingStarterSpecs(paths Paths, unused bool) map[string][]byte {
	specs := map[string][]byte{}
	for _, file := range (&Service{paths: paths}).layoutFiles() {
		if file.kind != writeKindSpec || !pathAbsent(file.physical) {
			continue
		}
		if unused || path.Base(file.logical) == "README.md" {
			specs[file.logical] = []byte(file.starter())
		}
	}
	return specs
}

func readMigrationTasks(paths Paths) ([]*Task, map[string][]byte, error) {
	entries, err := os.ReadDir(paths.TasksDir)
	if err != nil && !pathAbsent(paths.TasksDir) {
		return nil, nil, fmt.Errorf("read tasks: %w", fsCause(err))
	}
	var tasks []*Task
	bytesByPath := make(map[string][]byte)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".md" {
			continue
		}
		physical := filepath.Join(paths.TasksDir, entry.Name())
		data, err := os.ReadFile(physical)
		if err != nil {
			return nil, nil, fmt.Errorf("read task %s: %w", entry.Name(), fsCause(err))
		}
		task, err := decodeMigrationTaskStrict(data)
		if err != nil {
			return nil, nil, fmt.Errorf("parse task %s: %w", entry.Name(), err)
		}
		if entry.Name() != task.Frontmatter.ID+".md" {
			return nil, nil, fmt.Errorf("task filename %s does not match id %s", entry.Name(), task.Frontmatter.ID)
		}
		logical := path.Join(paths.LogicalPlanningDir, "tasks", entry.Name())
		task.Filename, task.Path = physical, logical
		tasks = append(tasks, task)
		bytesByPath[logical] = slices.Clone(data)
	}
	slices.SortFunc(tasks, func(a, b *Task) int { return strings.Compare(a.Frontmatter.ID, b.Frontmatter.ID) })
	return tasks, bytesByPath, nil
}
