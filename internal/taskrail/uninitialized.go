package taskrail

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// RequireInitialized refuses a repository that Taskrail never touched and names
// the init commands. A repository with traces of Taskrail is damaged instead, and
// passes: running init there could replace or hide work, and commands that read
// what is left must keep working (T-508).
func (s *Service) RequireInitialized() error {
	if s.unmarkedWithoutState() && !s.hasTaskrailTraces() {
		return WithMachineErrorCode(MachineCodeNotInitialized, errors.New(s.initAdvice()))
	}
	return nil
}

// unmarkedWithoutState tells a new or damaged repository from an older layout,
// which has a state file but no marker. Only a marker that has since gone, as after a
// loop child, yields the current layout.
func (s *Service) unmarkedWithoutState() bool {
	return s.paths.LayoutVersion != currentLayoutVersion && !exists(s.paths.ConfigFile) && pathAbsent(s.paths.StateFile)
}

// initAdvice cannot tell whether an existing directory is the project's own or
// what is left of Taskrail, so it covers both.
func (s *Service) initAdvice() string {
	for _, dir := range []string{s.paths.PlanningDir, s.paths.SpecsDir} {
		if exists(dir) {
			return fmt.Sprintf("repository is not initialized, but it has a %s directory; if Taskrail created it, restore the missing files; otherwise run taskrail init to preview what Taskrail would add (taskrail init --local works only while %s and %s hold no files)",
				s.paths.logicalManagedPath(dir), s.paths.LogicalSpecsDir, s.paths.LogicalPlanningDir)
		}
	}
	return "repository is not initialized; run taskrail init, or taskrail init --local for ignored local storage"
}

// hasTaskrailTraces looks for Taskrail paths on disk, in the Git index, and in HEAD,
// and for the exclusion that local init adds and linked worktrees share. An index or
// exclusion that cannot be read counts as a trace, because wrong advice to run init
// costs more than none.
func (s *Service) hasTaskrailTraces() bool {
	planning := s.paths.LogicalPlanningDir
	owned := []string{taskrailConfigDir, path.Join(planning, "STATE.md"), path.Join(planning, "tasks"), path.Join(planning, "reviews")}
	for _, name := range owned {
		if exists(filepath.Join(s.paths.RepoRoot, filepath.FromSlash(name))) {
			return true
		}
	}
	// A hook can export the GIT_DIR of another worktree.
	git := []string{"--git-dir=" + s.paths.GitDir, "--work-tree=" + s.paths.RepoRoot}
	list := append(slices.Clone(git), "ls-files")
	if gitNullable(s.paths.RepoRoot, append(git, "rev-parse", "--verify", "--quiet", "HEAD")...) != nil {
		list = append(list, "--with-tree=HEAD")
	}
	tracked, err := gitCommand(s.paths.RepoRoot, append(append(list, "--"), owned...)...)
	if err != nil || strings.TrimSpace(tracked) != "" {
		return true
	}
	excludePath, err := localExcludePath(s.paths)
	if err != nil {
		return true
	}
	exclude, err := readInitFile(excludePath)
	if err != nil {
		return true
	}
	_, err = localExcludeCandidate(exclude)
	return err != nil
}
