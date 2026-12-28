package taskrail

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/tessariq/taskrail/internal/repolock"
)

// The steps move files into the Git directory of the worktree, where neither
// `git add -A` nor `git clean` reaches them, and where Taskrail finds them again.
const (
	savedLocalPlanName = "taskrail-local-plan"
	savedArtifactsName = "taskrail-committed-artifacts"
)

// mixedStateError refuses committed and local plans in one worktree. It carries the
// refused paths, because the usual cause is a branch switch: Git replaces the ignored
// marker of a local plan without a warning (T-536).
type mixedStateError struct {
	at    string
	paths Paths
}

func (e *mixedStateError) Error() string {
	return "mixed committed/local Taskrail state at " + e.at
}

// explainMixedState adds the steps that restore both plans, if Git caused the refusal.
// Without such steps, it names temporary files that can be the cause. Any other mix keeps
// its plain refusal.
func explainMixedState(refusal error, lockFirst bool) error {
	var mixed *mixedStateError
	if !errors.As(refusal, &mixed) {
		return refusal
	}
	s := &Service{paths: mixed.paths}
	// Only where `lock status`, which that refusal names, works too.
	if _, err := DiscoverRecoveryPaths(s.paths.RepoRoot); err == nil {
		if _, err := inspectRecovery(s.paths); err != nil {
			return err
		}
	}
	steps := s.mixedStateSteps()
	if steps == "" {
		steps = leftoverStep(stagedFilesBelow(mixed.at)...)
	}
	if steps == "" {
		return refusal
	}
	if lockFirst {
		steps = s.unlessLocked(steps)
	}
	return fmt.Errorf("%w; %s", refusal, steps)
}

// stagedFilesBelow lists the files under root that have the name of a temporary file.
func stagedFilesBelow(root string) []string {
	var found []string
	_ = filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() && strings.HasPrefix(entry.Name(), stagedFilePrefix) {
			found = append(found, filepath.ToSlash(name))
		}
		return nil
	})
	return found
}

// leftoverStep covers temporary files that a recovery by an older build left behind. Their
// names prove nothing, so only the user can decide about them (T-510).
func leftoverStep(files ...string) string {
	if len(files) == 0 {
		return ""
	}
	return fmt.Sprintf("a killed Taskrail command can leave temporary files like %q; make sure that no Taskrail process is running, move them to a place outside this worktree, keep them until `taskrail validate` passes, and run the command again", files)
}

// unlessLocked holds the steps back while a command may still write the files they move.
func (s *Service) unlessLocked(steps string) string {
	if status, err := repolock.Inspect(s.lockRepository()); err != nil || status.Held {
		return "the repository mutation lock is held; " + lockStatusHint
	}
	return steps
}

func (s *Service) mixedStateSteps() string {
	switch {
	case s.paths.Storage.Mode == StorageLocal:
		move, moveBack := s.setArtifactsAside()
		if move == "" {
			return ""
		}
		return printable("Git does not track the files in "+path.Join(s.paths.LogicalPlanningDir, "artifacts")+"; they are usually artifacts of a committed plan that stayed after a branch switch. To set them aside", []string{s.markerTracked(false), move}, moveBack)
	case s.markerReplaced():
		if s.completeLocalPlan(s.localRoot()) {
			return s.setPlanAsideSteps()
		}
		return s.compareCopies("keep the complete one in the Git directory under that name, move the other one next to it under a free name, such as " + savedLocalPlanName + "-old")
	case exists(s.paths.ConfigFile) || !s.tracksOnly(""):
		return ""
	}
	if compare := s.compareBeforeRestore(); compare != "" {
		return compare
	}
	if s.completeLocalPlan(s.localRoot()) {
		return s.restoreSteps("this worktree has a complete local plan, but not its "+markerRelPath()+"; Git removes that file when you switch back from a branch with a committed plan. To create it again", "")
	}
	return ""
}

// compareCopies describes files in the place of the local plan beside a complete plan that
// was set aside. A move to another file system copies first and deletes last, so an
// interrupted one leaves an incomplete copy on either side.
func (s *Service) compareCopies(keep string) string {
	saved := s.savedPlans()
	if len(saved) == 0 {
		return ""
	}
	return fmt.Sprintf("this worktree has files of a local plan in %s and a local plan in %q, for example because a move was interrupted. Compare them, %s, and run the command again",
		localStorageRoot, saved[len(saved)-1], keep)
}

func (s *Service) compareBeforeRestore() string {
	return s.compareCopies("keep the complete one as " + localStorageRoot + ", move the other one to a free name in the Git directory, such as " + savedLocalPlanName + "-old")
}

func (s *Service) localRoot() string {
	return filepath.Join(s.paths.RepoRoot, filepath.FromSlash(localStorageRoot))
}

// completeLocalPlan tells a plan from the remains of a promotion and from stray files.
// The directories are the fixed ones of local storage: a committed marker can name others.
func (s *Service) completeLocalPlan(root string) bool {
	origin, err := os.ReadFile(filepath.Join(root, "runtime", "origin.json"))
	if err != nil {
		return false
	}
	_, err = decodeLocalOrigin(origin)
	planning := filepath.Join(root, defaultPlanningDir)
	return err == nil && fileExists(filepath.Join(planning, "STATE.md")) && dirExists(filepath.Join(planning, "tasks")) &&
		dirExists(filepath.Join(root, defaultSpecsDir))
}

// markerReplaced reports files of a local plan beside the marker of a committed one that
// Git put there. A committed marker that Git does not track has another cause.
func (s *Service) markerReplaced() bool {
	return s.paths.Storage.Mode == StorageCommitted && exists(s.paths.ConfigFile) &&
		pathsRejectLocalBesideCommitted(s.paths) != nil && s.tracksOnly(markerRelPath())
}

// refuseRecoveryAfterReplacedMarker stops a recovery beside the committed plan. A retained
// transaction is older than the switch, so files that Git wrote since can match it, and
// restoring its originals would change tracked files.
func (s *Service) refuseRecoveryAfterReplacedMarker() error {
	if s.paths.WorktreeRoot == "" || !s.markerReplaced() {
		return nil
	}
	return errors.New("Git replaced the marker of the local plan here with the one of a committed plan, so nothing can be recovered on this commit; check out the branch on which the command was interrupted, or after a merge the commit before it, and run `taskrail lock status` there")
}

// tracksOnly compares what Git tracks of the marker and the local plan.
func (s *Service) tracksOnly(want string) bool {
	tracked, err := worktreeGit(s.paths.RepoRoot, "ls-files", "--", markerRelPath(), localStorageRoot).Output()
	return err == nil && strings.TrimSpace(string(tracked)) == want
}

// markerTracked is the first step of a move that must not run after a switch, when the same
// command from the shell history would move files that are in use there.
func (s *Service) markerTracked(want bool) string {
	test := "test -z"
	if want {
		test = "test -n"
	}
	return test + ` "$(git -C ` + shellPath(s.paths.RepoRoot) + " ls-files " + markerRelPath() + `)"`
}

func (s *Service) setPlanAsideSteps() string {
	steps := []string{s.markerTracked(true)}
	note := ""
	// Artifacts are only ever set aside from the default directory.
	if artifacts, _ := s.savedPaths(savedArtifactsName); len(artifacts) != 0 && s.paths.LogicalPlanningDir == defaultPlanningDir {
		if last := len(artifacts) - 1; !exists(s.paths.ArtifactsDir) {
			// Before the plan, because these steps are only named while it is here.
			steps = append(steps, moveStep(artifacts[last], s.paths.ArtifactsDir))
			artifacts = artifacts[:last]
		}
		if len(artifacts) != 0 {
			note = fmt.Sprintf(" More artifacts of a committed plan are in %q; add them to planning/artifacts by hand.", artifacts)
		}
	}
	_, free := s.savedPaths(savedLocalPlanName)
	steps = append(steps, moveStep(s.localRoot(), free))
	return printable("Git replaced the marker of the local plan here with the one of a committed plan, for example in a branch switch or a merge. To set the local plan aside and use the committed one", steps,
		note+" On a commit without the committed plan, Taskrail names the steps that bring the local plan back. To use both at once, keep this worktree on such a commit, and check out the committed plan elsewhere with git worktree add")
}

// savedPlanSteps names the steps that bring back a plan that was set aside, so that no
// new, empty plan takes its place unnoticed.
func (s *Service) savedPlanSteps() string {
	if s.paths.GitDir == "" || exists(s.paths.ConfigFile) {
		return ""
	}
	saved := s.savedPlans()
	if len(saved) == 0 {
		return ""
	}
	if exists(s.localRoot()) {
		return s.unlessLocked(s.compareBeforeRestore())
	}
	last := saved[len(saved)-1]
	steps := s.restoreSteps(fmt.Sprintf("the local plan of this worktree was set aside in %s. To use it here", last), last)
	if steps == "" {
		return ""
	}
	if len(saved) > 1 {
		steps += fmt.Sprintf(". Older ones are in %q", saved[:len(saved)-1])
	}
	return s.unlessLocked(steps + ". To start a new plan instead, first give every " + savedLocalPlanName + " directory there another name, such as " + savedLocalPlanName + "-old, then run taskrail init --local")
}

func (s *Service) savedPlans() []string {
	saved, _ := s.savedPaths(savedLocalPlanName)
	return slices.DeleteFunc(saved, func(root string) bool { return !s.completeLocalPlan(root) })
}

// restoreSteps creates the marker of a local plan again, after moving the plan back when
// it was set aside in saved.
func (s *Service) restoreSteps(situation, saved string) string {
	if s.holdsCommittedFiles() {
		return ""
	}
	artifacts, moveBack := s.setArtifactsAside()
	marker, err := localMarkerBytes()
	if err != nil {
		return ""
	}
	exclude, err := s.excludeStep()
	if err != nil {
		return situation + ", first fix this and run the command again: " + err.Error()
	}
	// First, so that a repeated step stops on a branch that has a plan.
	steps := []string{"test ! -e " + shellPath(s.paths.ConfigFile)}
	if artifacts != "" {
		steps = append(steps, artifacts)
	}
	if exclude != "" {
		steps = append(steps, exclude)
	}
	if saved != "" {
		steps = append(steps, "mkdir -p "+shellPath(filepath.Dir(s.localRoot())), moveStep(saved, s.localRoot()))
	} else {
		steps = append(steps, "test -d "+shellPath(s.localRoot()))
	}
	steps = append(steps, printLines(string(marker))+" > "+shellPath(s.paths.ConfigFile))
	after := fmt.Sprintf(" This sets implementation_review_max_rounds to the default %d; if you had changed it, change it again", defaultImplementationReviewMaxRounds)
	if artifacts != "" {
		after += ". The steps also set artifacts of the committed plan aside." + moveBack
	}
	return printable(situation, steps, after)
}

// holdsCommittedFiles reports files of a committed plan other than untracked artifacts. A
// local plan beside them is a real mix.
func (s *Service) holdsCommittedFiles() bool {
	planning := filepath.Join(s.paths.RepoRoot, filepath.FromSlash(s.paths.LogicalPlanningDir))
	roots := []string{
		filepath.Join(s.paths.RepoRoot, filepath.FromSlash(s.paths.LogicalSpecsDir)),
		filepath.Join(s.paths.RepoRoot, taskrailConfigDir, "prompts"),
	}
	entries, err := os.ReadDir(planning)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return true
	}
	for _, entry := range entries {
		if entry.Name() != "artifacts" {
			roots = append(roots, filepath.Join(planning, entry.Name()))
		}
	}
	tracked, err := worktreeGit(s.paths.RepoRoot, "ls-files", "--", path.Join(s.paths.LogicalPlanningDir, "artifacts")).Output()
	return err != nil || len(tracked) != 0 || slices.ContainsFunc(roots, holdsFiles)
}

// setArtifactsAside returns the step that moves untracked artifacts of a committed plan out
// of the way of a local one, and the sentence that says how they come back. Later messages
// cannot be relied on for that: without a local plan, nothing is refused there.
func (s *Service) setArtifactsAside() (move, moveBack string) {
	artifacts := filepath.Join(s.paths.RepoRoot, filepath.FromSlash(s.paths.LogicalPlanningDir), "artifacts")
	if s.holdsCommittedFiles() || !holdsFiles(artifacts) {
		return "", ""
	}
	_, free := s.savedPaths(savedArtifactsName)
	return moveStep(artifacts, free), " On the branch with the committed plan, `" + moveStep(free, artifacts) + "` moves them back"
}

func holdsFiles(root string) bool {
	if !exists(root) {
		return false
	}
	holds, err := treeHoldsEntries(root)
	return holds || err != nil
}

// excludeStep keeps a restored plan out of `git add -A` when its exclusion is gone.
func (s *Service) excludeStep() (string, error) {
	exclude, err := s.planLocalExclude()
	if err != nil {
		return "", err
	}
	if err := s.refuseHiddenFiles(exclude); err != nil {
		return "", err
	}
	switch {
	case exclude.reused():
		return "", nil
	case exclude.leftover():
		return "", fmt.Errorf("the entry in %s covers only what a promotion left; delete the lines %s from it, and add the lines %s and %s/ in this order directly below %q",
			exclude.path, strings.Join(promotedExclusions, " and "), markerRelPath(), localStorageRoot, localExcludeBegin)
	}
	block, err := localExcludeCandidate(nil)
	if err != nil {
		return "", err
	}
	file := shellPath(exclude.path)
	// The block must not land twice when a later step fails and the command is repeated. The
	// empty line ends a last line without a line break.
	return "mkdir -p " + shellPath(filepath.Dir(exclude.path)) + " && { grep -qs '" + localExcludeBegin + "' " + file + " || " +
		printLines("\n"+string(block)) + " >> " + file + "; }", nil
}

// savedPaths lists the directories that the steps moved into the Git directory, oldest
// first, and the path for the next one.
func (s *Service) savedPaths(name string) (saved []string, free string) {
	numbered := func(number int) string {
		if number > 1 {
			return name + "-" + strconv.Itoa(number)
		}
		return name
	}
	entries, _ := os.ReadDir(s.paths.GitDir)
	var numbers []int
	for _, entry := range entries {
		number := 1
		if suffix, found := strings.CutPrefix(entry.Name(), name+"-"); found {
			number, _ = strconv.Atoi(suffix)
		}
		// The steps never write a name such as -1 or -02, so those are the user's.
		if entry.Name() == numbered(number) {
			numbers = append(numbers, number)
		}
	}
	slices.Sort(numbers)
	next := 1
	for _, number := range numbers {
		saved = append(saved, filepath.Join(s.paths.GitDir, numbered(number)))
		next = number + 1
	}
	return saved, filepath.Join(s.paths.GitDir, numbered(next))
}

// moveStep refuses an existing destination, which mv would nest into or overwrite.
func moveStep(from, to string) string {
	return "test ! -e " + shellPath(to) + " && mv " + shellPath(from) + " " + shellPath(to)
}

func printLines(text string) string {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	return `printf '%s\n' '` + strings.Join(lines, "' '") + "'"
}

// shellPath uses slashes, because on Windows the steps run in Git Bash.
func shellPath(name string) string {
	return "'" + strings.ReplaceAll(filepath.ToSlash(name), "'", `'\''`) + "'"
}

// printable puts the steps on one line, which text, JSON, and violations show alike. A path
// that a terminal cannot show safely, or that ends the quoted command early, gets none.
func printable(before string, steps []string, after string) string {
	command := strings.Join(steps, " && ")
	if strings.ContainsFunc(command, func(char rune) bool { return char == '`' || !strconv.IsPrint(char) }) {
		quoted := strconv.Quote(before)
		return quoted[1:len(quoted)-1] + ", follow \"A local plan and a committed plan on different branches\" in docs/commands.md by hand, because a path here has characters that a command cannot show"
	}
	return before + ", run `" + command + "`." + after
}

func localMarkerBytes() ([]byte, error) {
	cfg := currentLayoutConfig()
	cfg.StorageMode = StorageLocal
	return renderLayoutMarker(cfg)
}
