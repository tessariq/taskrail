package taskrail

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// refuseExposedFiles stops a promotion while a file of another worktree matches rules that
// it removes, such as a local plan there: all worktrees share the exclusions, so Git would
// show it, and `git add -A` would commit it (T-559). The marker of a committed plan has to
// become visible, and the kept paths stay excluded. A worktree that cannot be checked also
// stops the promotion.
func (s *Service) refuseExposedFiles(rules []string, kept []LocalPromoteEntry) error {
	if len(rules) == 0 {
		return nil
	}
	refuse := func(err error) error {
		return WithMachineErrorCode(MachineCodePathBlocked,
			fmt.Errorf("local promotion could show Git files of a local plan, or skills, in another worktree, because all worktrees share the exclusions that it removes; the check failed: %w", err))
	}
	worktrees, err := s.otherWorktrees()
	if err != nil {
		return refuse(fmt.Errorf("%w; run git worktree list here to see the cause", err))
	}
	if err := s.refuseUnlistedWorktrees(worktrees); err != nil {
		return refuse(err)
	}
	checked := map[string]bool{}
	for _, worktree := range worktrees {
		if worktree.bare {
			if err := s.refuseBareWorktree(rules); err != nil {
				return refuse(err)
			}
			continue
		}
		git, err := s.locatedWorktree(worktree)
		if err != nil {
			return refuse(err)
		}
		// Two records can lead to one directory. The other one would never be checked.
		isMain, isThis := sameDirectory(git.GitDir, s.paths.GitCommonDir), sameDirectory(git.GitDir, s.paths.GitDir)
		if checked[git.GitDir] || isMain != worktree.isMain || isThis != sameDirectory(git.WorktreeRoot, s.paths.WorktreeRoot) {
			return refuse(fmt.Errorf("Git records %s in place of another worktree; if one was there before and was moved, run git worktree repair with its new path; if core.worktree names that directory by mistake, correct it; a copy of a worktree cannot be promoted", git.WorktreeRoot))
		}
		checked[git.GitDir] = true
		if isThis {
			continue
		}
		name, err := exposedFile(git.WorktreeRoot, rules, kept)
		if err != nil {
			return refuse(err)
		}
		if name != "" {
			return WithMachineErrorCode(MachineCodeWriteConflict, exposedFileError(git, name))
		}
	}
	return nil
}

// refuseBareWorktree looks for files beside a repository that is only marked as bare. Git
// lists nothing there until the mark is gone, and would then show them.
func (s *Service) refuseBareWorktree(rules []string) error {
	root, found := strings.CutSuffix(s.paths.GitCommonDir, string(filepath.Separator)+".git")
	// Also reads config.worktree of the main worktree.
	if recorded, err := gitCommand(s.paths.WorktreeRoot, "--git-dir="+s.paths.GitCommonDir, "config", "core.worktree"); err == nil {
		found = true
		if root = filepath.FromSlash(strings.TrimSuffix(recorded, "\n")); !filepath.IsAbs(root) {
			root = filepath.Join(s.paths.GitCommonDir, root)
		}
	}
	if !found {
		return nil // An ordinary bare repository.
	}
	for _, rule := range rules {
		file := filepath.Join(root, filepath.FromSlash(rule))
		if _, err := os.Lstat(file); !os.IsNotExist(err) {
			return fmt.Errorf("the repository is marked as bare, but there is %s; if %s is its main worktree, run git config core.bare false there, or git config --worktree core.bare false if the mark is in config.worktree; otherwise move that path away", file, root)
		}
	}
	return nil
}

// refuseUnlistedWorktrees notices a worktree that `git worktree list` skips without a
// word, because its record is damaged, while Git still works in it.
func (s *Service) refuseUnlistedWorktrees(listed []gitWorktree) error {
	records := filepath.Join(s.paths.GitCommonDir, "worktrees")
	entries, err := os.ReadDir(records)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("the linked worktrees cannot be read: %w", err)
	}
	unlisted := 0
	for _, entry := range entries {
		if entry.IsDir() {
			unlisted++
		}
	}
	for _, worktree := range listed {
		if !worktree.isMain {
			unlisted--
		}
	}
	if unlisted <= 0 {
		return nil
	}
	return fmt.Errorf("git worktree list leaves out %d of the worktrees recorded in %s; run git worktree repair with the path of each missing one, and git worktree prune only if it was deleted", unlisted, records)
}

// locatedWorktree also refuses another repository that took the place of the worktree.
func (s *Service) locatedWorktree(worktree gitWorktree) (gitContext, error) {
	root, found := worktree.locate()
	if found {
		git, err := discoverGitWorktree(physicalPath(root))
		if err != nil {
			return gitContext{}, fmt.Errorf("the worktree at %s cannot be read: %w; if its .git file is damaged, run git worktree repair with that path", root, err)
		}
		if sameDirectory(git.GitCommonDir, s.paths.GitCommonDir) {
			return git, nil
		}
		if worktree.isMain {
			return gitContext{}, fmt.Errorf("another repository is at %s, which core.worktree in %s names as the main worktree; correct it", root, filepath.Join(s.paths.GitCommonDir, "config"))
		}
		// Neither prune nor repair changes a record while a repository is in its place.
		return gitContext{}, fmt.Errorf("another repository is at %s, where Git records a worktree of this one; if that worktree was deleted, move the other repository away and run git worktree prune; if this repository is a copy of that one, delete the record of that worktree in %s",
			root, filepath.Join(s.paths.GitCommonDir, "worktrees"))
	}
	if _, err := os.Lstat(filepath.Join(root, ".git")); !os.IsNotExist(err) {
		return gitContext{}, fmt.Errorf("the worktree at %s cannot be read; fix the cause: %w", root, err)
	}
	if worktree.isMain {
		return gitContext{}, fmt.Errorf("Git does not record where the main worktree of %s is; run `git config --file %s core.worktree` with its absolute path",
			root, shellPath(filepath.Join(s.paths.GitCommonDir, "config")))
	}
	unlock := ""
	if worktree.locked {
		unlock = "git worktree unlock and then "
	}
	return gitContext{}, fmt.Errorf("there is no worktree at %s; if it is on a drive that is not mounted, mount it; if it was moved, run git worktree repair with its new path; if it was deleted, run %sgit worktree prune", root, unlock)
}

// exposedFile returns an untracked file of the worktree at root that the rules cover, first
// one of a plan. It counts files that are visible already: a plan there is a plan, whatever
// hides it.
func exposedFile(root string, rules []string, kept []LocalPromoteEntry) (string, error) {
	// Git only warns about a directory that it cannot read, and then leaves out its files. A
	// core.worktree would make it list another directory.
	var untracked, problems strings.Builder
	command := worktreeGit(root, slices.Concat([]string{"--work-tree=" + root, "ls-files", "-z", "--others", "--"}, rules)...)
	command.Stdout, command.Stderr = &untracked, &problems
	if err := command.Run(); err != nil || problems.Len() != 0 {
		return "", fmt.Errorf("Git cannot list the untracked files of the worktree at %s; fix the cause there: %s", root, cmp.Or(strings.TrimSpace(problems.String()), fmt.Sprint(err)))
	}
	firstSkill := ""
	for name := range strings.SplitSeq(untracked.String(), "\x00") {
		if name == "" || name == markerRelPath() && holdsCommittedMarker(root) ||
			slices.ContainsFunc(kept, func(entry LocalPromoteEntry) bool { return strings.HasPrefix(name, entry.Path+"/") }) {
			continue
		}
		if !isSkillDestination(name) {
			return name, nil
		}
		if firstSkill == "" {
			firstSkill = name
		}
	}
	return firstSkill, nil
}

func holdsCommittedMarker(root string) bool {
	data, err := os.ReadFile(markerPath(root))
	if err != nil {
		return false
	}
	marker, err := decodeLayoutMarkerStrict(data)
	return err == nil && marker.StorageMode != StorageLocal && marker.MigrationFence == nil
}

// exposedFileError names a step that keeps the plan. It goes where Taskrail finds it
// again (T-536), because a plan that is moved back by hand would no longer be excluded.
func exposedFileError(git gitContext, name string) error {
	file := filepath.Join(git.WorktreeRoot, filepath.FromSlash(name))
	if isSkillDestination(name) {
		return fmt.Errorf("local promotion with skills would show Git %s, because all worktrees share the exclusions of skills; leave the skills excluded, without --with-skills, or first move all uncommitted skills there out of .agents/skills and .claude/skills, or run git add -f on them if they belong in a commit there", file)
	}
	other := &Service{paths: Paths{RepoRoot: git.WorktreeRoot, GitDir: git.GitDir}}
	if !other.completeLocalPlan(other.localRoot()) {
		return fmt.Errorf("local promotion would show Git %s, because all worktrees share the exclusions that it removes; first move that file out of the worktree if it is left from a local plan, or run git add -f on it if it belongs in a commit there", file)
	}
	_, free := other.savedPaths(savedLocalPlanName)
	steps := []string{moveStep(other.localRoot(), free)}
	unneeded, note := other.localRoot(), ""
	if name == markerRelPath() {
		marker := markerPath(git.WorktreeRoot)
		steps, unneeded = append(steps, "rm "+shellPath(marker)), filepath.Dir(marker)
		note = " If you changed implementation_review_max_rounds there, note its value first."
	}
	return fmt.Errorf("local promotion would show Git the local plan of another worktree, %s, because all worktrees share the exclusions that it removes; %s", git.WorktreeRoot,
		printable("to set that plan aside", steps, fmt.Sprintf("%s Run taskrail status there afterwards for the steps that bring it back. If nobody needs that plan, delete %q instead", note, unneeded)))
}
