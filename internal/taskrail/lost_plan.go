package taskrail

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// lostPlanFiles are the files of the planning directory that Git has and the worktree
// lacks, by what brings them back.
type lostPlanFiles struct {
	sparse    []string // left out by a sparse checkout, where git checkout finds nothing
	staged    []string // in the index, whose edits a checkout from HEAD would drop
	committed []string // only in HEAD, as after git rm
	unmerged  []string // in a conflict, which a checkout would decide
}

func (l lostPlanFiles) all() []string {
	return slices.Concat(l.sparse, l.staged, l.committed, l.unmerged)
}

// refuseLostPlan stops an upgrade of a project whose state or tasks are only missing in
// the worktree. The upgrade creates the files that an unused project lacks (T-594), so the
// loss would look like a new, valid plan (T-602). The marker proves nothing, because an
// unused project can have it in a commit too.
func refuseLostPlan(paths Paths) error {
	if paths.GitCommonDir == "" || !slices.ContainsFunc([]string{"HEAD", "objects", "refs"}, func(name string) bool {
		return exists(filepath.Join(paths.GitCommonDir, name))
	}) {
		return nil // No repository. A damaged one still has some of these.
	}
	statePath, tasks := path.Join(paths.LogicalPlanningDir, "STATE.md"), path.Join(paths.LogicalPlanningDir, "tasks")
	lost, err := findLostPlanFiles(paths)
	if err != nil {
		if !pathAbsent(paths.StateFile) {
			return nil // The upgrade creates no plan, and works without Git.
		}
		return WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf(
			"%s is missing, and Git does not answer whether it has a plan here: %w; run `git status` in the root directory of the repository to see why, correct that, and run the command again", statePath, err))
	}
	files := lost.all()
	isPlan := func(name string) bool {
		// Git has a link in place of a directory under the name of that directory.
		linked := name == tasks || name == paths.LogicalPlanningDir
		return linked || name == statePath || path.Dir(name) == tasks && path.Ext(name) == ".md"
	}
	plan := slices.DeleteFunc(slices.Clone(files), func(name string) bool { return !isPlan(name) })
	if len(plan) == 0 {
		return nil
	}
	message := fmt.Sprintf("Git has files of the plan that are missing here: %s; %s, and run the command again", someNames(plan), lost.steps(paths))
	if len(lost.sparse) != len(files) {
		message += "; if you moved or removed them on purpose, commit the removal first"
	}
	return WithMachineFailure(MachineFailure{Code: MachineCodeRepositoryInvalid, Paths: files}, fmt.Errorf("%s", message))
}

func findLostPlanFiles(paths Paths) (lostPlanFiles, error) {
	var lost lostPlanFiles
	// With a damaged .git here, Git would search an outer repository instead.
	git := func(args ...string) ([]string, error) {
		output, err := worktreeGit(paths.RepoRoot, append([]string{"--git-dir=" + paths.GitDir, "--work-tree=" + paths.RepoRoot, "--literal-pathspecs"}, args...)...).Output()
		return strings.FieldsFunc(string(output), func(char rune) bool { return char == 0 }), err
	}
	missing := func(name string) bool {
		_, err := os.Lstat(filepath.Join(paths.RepoRoot, filepath.FromSlash(name)))
		return isAbsent(err)
	}
	index, err := git("ls-files", "-t", "-z", "--", paths.LogicalPlanningDir)
	if err != nil {
		return lost, fmt.Errorf("list the Git index: %w", err)
	}
	indexed := map[string]bool{}
	for _, entry := range index {
		tag, name, _ := strings.Cut(entry, " ")
		known := indexed[name] // An unmerged file is listed once for each side.
		indexed[name] = true
		switch {
		case known || !missing(name):
		case tag == "M":
			lost.unmerged = append(lost.unmerged, name)
		case tag == "S":
			lost.sparse = append(lost.sparse, name)
		case tag == "H":
			lost.staged = append(lost.staged, name)
		}
	}
	if _, err := git("rev-parse", "--verify", "--quiet", "HEAD"); gitExitCode(err) == 1 {
		return lost, nil // No commit yet.
	}
	committed, err := git("ls-tree", "-r", "-z", "--name-only", "HEAD", "--", paths.LogicalPlanningDir)
	if err != nil {
		return lost, fmt.Errorf("list the current commit: %w", err)
	}
	for _, name := range committed {
		if !indexed[name] && missing(name) {
			lost.committed = append(lost.committed, name)
		}
	}
	return lost, nil
}

// steps are commands that every shell reads alike. They replace no file that exists, so
// a directory stands for its files only if it holds none and one command covers it.
func (l lostPlanFiles) steps(paths Paths) string {
	const byHand = "restore them with Git"
	files := l.all()
	blocked := func(name string) bool { // git checkout deletes a file in place of a directory.
		return fileInTheWay(paths.RepoRoot, name, func(string) string { return "" }) != ""
	}
	if len(l.unmerged) != 0 || slices.ContainsFunc(files, blocked) {
		return byHand
	}
	var commands []string
	for _, group := range []struct {
		command string
		files   []string
	}{{sparseCheckoutAdd, l.sparse}, {"git checkout --", l.staged}, {"git checkout HEAD --", l.committed}} {
		if len(group.files) == 0 {
			continue
		}
		targets := group.files
		if len(targets) == len(files) {
			targets = withLostDirectories(paths, targets)
		}
		if group.command == sparseCheckoutAdd {
			if targets = sparseTargets(paths, targets); targets == nil {
				return byHand
			}
		}
		command := fmt.Sprintf("%s \"%s\"", group.command, strings.Join(targets, `" "`))
		// cmd.exe reads up to 8191 characters.
		if slices.ContainsFunc(targets, unsafeInCommand) || len(command) > 8000 {
			return byHand
		}
		commands = append(commands, "`"+command+"`")
	}
	return "in the root directory of the repository, run " + strings.Join(commands, ", then ")
}

const sparseCheckoutAdd = "git sparse-checkout add"

// sparseTargets returns nil if no sparse checkout is active, as for a file that was only
// marked by git update-index. Cone mode takes only directories.
// Git always records it, so without a record these are patterns.
func sparseTargets(paths Paths, targets []string) []string {
	setting := func(name string) string {
		value := gitNullable(paths.RepoRoot, "config", "--type=bool", name)
		if value == nil {
			return ""
		}
		return *value
	}
	switch {
	case setting("core.sparseCheckout") != "true" || !exists(filepath.Join(paths.GitDir, "info", "sparse-checkout")):
		return nil
	case setting("core.sparseCheckoutCone") == "true":
		return []string{paths.LogicalPlanningDir}
	default:
		return targets
	}
}

func withLostDirectories(paths Paths, files []string) []string {
	if !holdsFiles(paths.PlanningDir) {
		return []string{paths.LogicalPlanningDir}
	}
	if holdsFiles(paths.TasksDir) {
		return files
	}
	tasks := path.Join(paths.LogicalPlanningDir, "tasks")
	others := slices.DeleteFunc(slices.Clone(files), func(name string) bool { return pathContains(tasks, name) })
	if len(others) == len(files) {
		return files
	}
	return append(others, tasks)
}

// unsafeInCommand reports a name that a shell or a terminal would change between double
// quotes, or that Git reads as a pattern, which can match an edited file. PowerShell also
// ends a string at typographic quotes, so only ASCII is safe.
func unsafeInCommand(name string) bool {
	return strings.HasPrefix(name, ":") || strings.ContainsAny(name, "\"\\$`%!*?[") || strings.ContainsFunc(name, func(char rune) bool { return char < ' ' || char > '~' })
}

func someNames(names []string) string {
	const shown = 10 // Every name is in the paths of the JSON error.
	quoted := make([]string, 0, shown)
	for _, name := range names[:min(shown, len(names))] {
		quoted = append(quoted, strconv.Quote(name))
	}
	list := strings.Join(quoted, ", ")
	if more := len(names) - shown; more > 0 {
		list += fmt.Sprintf(", and %d more", more)
	}
	return list
}
