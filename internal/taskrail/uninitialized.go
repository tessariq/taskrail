package taskrail

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
)

// RequireInitialized refuses a worktree without a plan and names the init commands that
// work there, or the steps that bring back a local plan that was set aside (T-536). One
// with traces of a lost plan is damaged instead, and passes: running init there could
// replace or hide work, and commands that read what is left must keep working (T-508).
func (s *Service) RequireInitialized() error {
	if !s.unmarkedWithoutState() {
		return nil
	}
	if steps := s.savedPlanSteps(); steps != "" {
		return WithMachineErrorCode(MachineCodeNotInitialized, errors.New(steps))
	}
	if s.hasTaskrailTraces() {
		return nil
	}
	exclude, err := s.planLocalExclude()
	if err != nil {
		// Like a trace: init --local refuses here.
		return nil
	}
	var advice string
	if exclude.leftover() {
		advice = s.leftoverAdvice(exclude)
	} else {
		advice = s.initAdvice(exclude)
	}
	if saved := s.savedPlans(); len(saved) != 0 {
		// Files of the project stand in its way here, so there are no steps.
		advice += fmt.Sprintf("; a local plan of this worktree is set aside in %q", saved)
	}
	if outer := s.outerPlanRoot(); outer != "" {
		advice += fmt.Sprintf("; the plan in %s is not used in %s, which is a Git worktree of its own", outer, s.paths.RepoRoot)
	}
	return WithMachineErrorCode(MachineCodeNotInitialized, errors.New(advice))
}

// outerPlanRoot finds a plan around this worktree, if it can. No command uses it here,
// but the user of a submodule or another nested repository may expect that (T-542).
func (s *Service) outerPlanRoot() string {
	outer, _, _ := discoverManagedRoot(filepath.Dir(s.paths.RepoRoot), "")
	return outer
}

// leftoverPlan explains a block without a plan. Nothing records whose plan it was, so
// the text must hold for a deleted plan and for one that still exists elsewhere.
func leftoverPlan(excludePath string) string {
	return excludePath + " still has the entry of a local plan: one in another worktree, or one that was promoted or deleted, for example by git clean -fdx"
}

// leftoverAdvice names only local init, because a committed one refuses while a full
// block makes Git ignore its marker (T-534).
func (s *Service) leftoverAdvice(exclude localExcludePlan) string {
	advice := "this worktree has no Taskrail plan, but " + leftoverPlan(exclude.path) + "; if a plan is missing here, restore .taskrail first; otherwise "
	if err := s.refuseHiddenFiles(exclude); err != nil {
		return advice + "taskrail init --local starts a new, empty plan, but not yet: " + err.Error()
	}
	advice += "run taskrail init --local to start a new, empty plan"
	if exists(s.paths.PlanningDir) || exists(s.paths.SpecsDir) {
		advice += fmt.Sprintf(", which works only while %s and %s hold no files", s.paths.LogicalSpecsDir, s.paths.LogicalPlanningDir)
	}
	return advice
}

// unmarkedWithoutState tells a new or damaged repository from an older layout,
// which has a state file but no marker. Only a marker that has since gone, as after a
// loop child, yields the current layout.
func (s *Service) unmarkedWithoutState() bool {
	return s.paths.LayoutVersion != currentLayoutVersion && !exists(s.paths.ConfigFile) && pathAbsent(s.paths.StateFile)
}

// initAdvice names what stops either init, so that nobody follows it into a refusal. It
// cannot tell whether an existing directory is the project's own or what is left of
// Taskrail, so it covers both.
func (s *Service) initAdvice(exclude localExcludePlan) string {
	advice := "repository is not initialized; run taskrail init, or taskrail init --local for ignored local storage"
	for _, dir := range []string{s.paths.PlanningDir, s.paths.SpecsDir} {
		if s.holdsUserFiles(dir) {
			advice = fmt.Sprintf("repository is not initialized, but it has a %s directory; if Taskrail created it, restore the missing files; otherwise run taskrail init to preview what Taskrail would add (taskrail init --local works only while %s and %s hold no files)",
				s.paths.logicalManagedPath(dir), s.paths.LogicalSpecsDir, s.paths.LogicalPlanningDir)
			break
		}
	}
	if err := s.refuseIgnoredMarker(); err != nil {
		advice += "; taskrail init does not work yet: " + err.Error()
	}
	if err := s.refuseHiddenFiles(exclude); err != nil {
		advice += "; taskrail init --local does not work yet: " + err.Error()
	}
	return advice
}

// hasTaskrailTraces looks for Taskrail paths on disk, in the Git index, and in HEAD.
// An index that cannot be read counts as a trace, because wrong advice to run init
// costs more than none.
func (s *Service) hasTaskrailTraces() bool {
	planning := s.paths.LogicalPlanningDir
	owned := []string{taskrailConfigDir, path.Join(planning, "STATE.md"), path.Join(planning, "tasks"), path.Join(planning, "reviews")}
	for _, name := range owned {
		if exists(filepath.Join(s.paths.RepoRoot, filepath.FromSlash(name))) {
			return true
		}
	}
	// With a damaged .git here, Git would search an outer repository instead.
	git := []string{"--git-dir=" + s.paths.GitDir, "--work-tree=" + s.paths.RepoRoot}
	list := append(slices.Clone(git), "ls-files")
	if gitNullable(s.paths.RepoRoot, append(git, "rev-parse", "--verify", "--quiet", "HEAD")...) != nil {
		list = append(list, "--with-tree=HEAD")
	}
	tracked, err := worktreeGit(s.paths.RepoRoot, append(append(list, "--"), owned...)...).Output()
	return err != nil || len(tracked) != 0
}
