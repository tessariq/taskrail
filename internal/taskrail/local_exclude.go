package taskrail

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tessariq/taskrail/internal/durabletx"
)

const localExcludeBegin = "# taskrail local planning begin"
const localExcludeEnd = "# taskrail local planning end"

// localExcludeCandidate returns the exclusion that a new local plan needs. Linked
// worktrees share the file and a deleted plan leaves its block behind, so a block that
// Taskrail wrote is reused: as it is when it covers a plan, and widened when promotion
// narrowed it to artifacts and runtime (T-533).
func localExcludeCandidate(original []byte) ([]byte, error) {
	text := string(original)
	plan := []string{markerRelPath(), localStorageRoot + "/"}
	if !namesLocalPlan(text) {
		if text = strings.TrimSuffix(text, "\n"); text != "" {
			text += "\n"
		}
		return []byte(text + localExcludeBegin + "\n" + strings.Join(plan, "\n") + "\n" + localExcludeEnd + "\n"), nil
	}
	// Git also accepts CRLF here, but any other difference can change a rule.
	raw := strings.Split(text, "\n")
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	begin, end := slices.Index(lines, localExcludeBegin), slices.Index(lines, localExcludeEnd)
	if begin < 0 || end < begin || namesLocalPlan(strings.Join(slices.Concat(lines[:begin], lines[end+1:]), "\n")) {
		return nil, errLocalExcludeForeign
	}
	block := lines[begin+1 : end]
	if len(block) >= len(plan) && slices.Equal(block[:len(plan)], plan) && onlyPackagedSkills(block[len(plan):]) {
		return original, nil
	}
	skills := len(block) - len(promotedExclusions)
	if skills < 0 || !slices.Equal(block[skills:], promotedExclusions) || !onlyPackagedSkills(block[:skills]) {
		return nil, errLocalExcludeForeign
	}
	return []byte(strings.Join(slices.Concat(raw[:begin+1], plan, block[:skills], raw[end:]), "\n")), nil
}

// promotedExclusions are what promotion leaves of the lines of a local plan.
var promotedExclusions = []string{path.Join(localStorageRoot, defaultPlanningDir, "artifacts") + "/", localStorageRoot + "/runtime/"}

var errLocalExcludeForeign = errors.New("it was changed, or Taskrail did not write it")

func namesLocalPlan(exclude string) bool {
	return strings.Contains(exclude, localExcludeBegin) || strings.Contains(exclude, localExcludeEnd) || strings.Contains(exclude, localStorageRoot)
}

// onlyPackagedSkills accepts a subset, because promotion keeps only the exclusions of
// skills that Git does not track.
func onlyPackagedSkills(lines []string) bool {
	names, err := packagedSkillNames()
	if err != nil {
		return false
	}
	unused := map[string]bool{}
	for _, target := range shippableSkillTargets {
		for _, name := range names {
			unused[path.Join(filepath.ToSlash(target), name)] = true
		}
	}
	for _, line := range lines {
		if !unused[line] {
			return false
		}
		delete(unused, line) // a repeated line is not one that Taskrail wrote
	}
	return true
}

// planLocalExclude reads the effective Git exclusion and its candidate for a new plan.
func (s *Service) planLocalExclude() (localExcludePlan, error) {
	excludePath, err := localExcludePath(s.paths)
	if err != nil {
		return localExcludePlan{}, err
	}
	original, err := readInitFile(excludePath)
	if err != nil {
		return localExcludePlan{}, fmt.Errorf("inspect Git exclusion: %w", err)
	}
	candidate, err := localExcludeCandidate(original)
	if err != nil {
		return localExcludePlan{}, WithMachineErrorCode(MachineCodePathBlocked,
			fmt.Errorf("cannot start a local plan beside the entry in %s: %w; correct it by hand, or remove it if no worktree of this repository has a %s directory", excludePath, err, localStorageRoot))
	}
	return localExcludePlan{path: excludePath, original: original, candidate: candidate}, nil
}

type localExcludePlan struct {
	path      string
	original  []byte
	candidate []byte
}

// leftover reports that an earlier local plan left its block in the exclusion.
func (p localExcludePlan) leftover() bool { return namesLocalPlan(string(p.original)) }

func (p localExcludePlan) reused() bool { return bytes.Equal(p.original, p.candidate) }

func (p localExcludePlan) addedRules() []string {
	before, _ := splitLocalExclusions(string(p.original))
	after, _ := splitLocalExclusions(string(p.candidate))
	added := []string{}
	for rule := range after {
		if !before[rule] {
			added = append(added, rule)
		}
	}
	return added
}

// transaction keeps a reused block out of the published members, so that no failure or
// recovery of this start rewrites what the plan of another worktree depends on.
func (p localExcludePlan) transaction(gitCommonDir string) (members []durabletx.Member, consumed []durabletx.Path) {
	reported, rel := filepath.ToSlash(p.path), gitRelativePath(gitCommonDir, p.path)
	if p.reused() {
		return nil, []durabletx.Path{{Kind: durabletx.Git, Reported: reported, Path: rel}}
	}
	return []durabletx.Member{{Kind: durabletx.Git, Reported: reported, Path: rel, Content: p.candidate, PreSemantic: true}}, nil
}

// refuseHiddenFiles stops the rules of a new plan from hiding files that another worktree
// has not committed yet, such as the marker of a committed plan or its skills: its next
// commit would silently lack them. Beside an existing block, a worktree that cannot be
// checked also stops the start. Without one, only a file that was found does (T-534).
func (s *Service) refuseHiddenFiles(plan localExcludePlan) error {
	added := plan.addedRules()
	if len(added) == 0 {
		return nil
	}
	worktrees, err := s.otherWorktrees()
	if err != nil {
		if !plan.leftover() {
			return nil
		}
		return err
	}
	for _, worktree := range worktrees {
		if worktree.bare {
			continue
		}
		name, err := worktree.uncommittedMatch(plan.leftover(), added)
		if err != nil && plan.leftover() {
			return err
		}
		if name != "" {
			return WithMachineErrorCode(MachineCodePathBlocked,
				fmt.Errorf("a local plan here would make Git ignore %s, which is not committed yet; commit it first, or move it away if it does not belong in a commit", name))
		}
	}
	return nil
}

// gitWorktree is one entry of `git worktree list`. Its root can be gone.
type gitWorktree struct {
	root                 string
	isMain, bare, locked bool
}

// otherWorktrees leaves out this worktree if it is the main one. A linked worktree finds
// itself in the list.
func (s *Service) otherWorktrees() ([]gitWorktree, error) {
	list, err := gitCommand(s.paths.WorktreeRoot, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, fmt.Errorf("list Git worktrees: %w", err)
	}
	var others []gitWorktree
	for i, entry := range strings.Split(strings.TrimSpace(list), "\n\n") {
		lines := strings.Split(entry, "\n")
		isMain := i == 0 // Git lists the main worktree first
		if isMain && s.paths.GitDir == s.paths.GitCommonDir {
			continue
		}
		others = append(others, gitWorktree{
			root: strings.TrimPrefix(lines[0], "worktree "), isMain: isMain, bare: slices.Contains(lines, "bare"),
			locked: slices.ContainsFunc(lines, func(line string) bool { return line == "locked" || strings.HasPrefix(line, "locked ") }),
		})
	}
	return others, nil
}

// locate returns the directory of the worktree and whether one is there.
func (w gitWorktree) locate() (root string, found bool) {
	root = w.root
	if w.isMain {
		// The Git directory of a submodule, or a separate one, is listed instead, or its parent
		// if it is named .git. Only the first records its worktree.
		top, err := worktreeGit(root, "rev-parse", "--show-toplevel").Output()
		if recorded := strings.TrimSuffix(string(top), "\n"); err == nil && exists(filepath.Join(recorded, ".git")) {
			root = recorded
		}
	}
	return root, exists(filepath.Join(root, ".git"))
}

// uncommittedMatch returns a visible untracked file of a worktree that the rules would hide.
func (w gitWorktree) uncommittedMatch(leftover bool, rules []string) (string, error) {
	root, found := w.locate()
	if !found {
		step := "if it was moved, run git worktree repair with its new path; if it was deleted, run git worktree prune"
		if w.isMain {
			step = "Git does not record where the main worktree is, so use a separate clone for this plan"
		}
		return "", WithMachineErrorCode(MachineCodePathBlocked,
			fmt.Errorf("a local plan here could make Git ignore uncommitted Taskrail files of another worktree, and there is no worktree to check at %s; %s", root, step))
	}
	visible, err := worktreeGit(root, slices.Concat([]string{"ls-files", "-z", "--others", "--exclude-standard", "--"}, rules)...).Output()
	if err != nil {
		return "", fmt.Errorf("list untracked files of worktree %s: %w", root, err)
	}
	marker, _, err := readMarker(root)
	hasLocalPlan := err == nil && marker.StorageMode == StorageLocal
	for name := range strings.SplitSeq(string(visible), "\x00") {
		if name == "" || strings.HasPrefix(name, localStorageRoot+"/") {
			continue
		}
		// A local plan is never committed. Its skills can be: beside a block, a visible one is
		// a skill that the user stopped excluding.
		if hasLocalPlan && (name == markerRelPath() || !leftover && isStampedSkill(root, name)) {
			continue
		}
		return filepath.Join(root, filepath.FromSlash(name)), nil
	}
	return "", nil
}

func isStampedSkill(root, name string) bool {
	if !isSkillDestination(name) {
		return false
	}
	data, err := readInitFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		return false
	}
	version, err := skillVersionOf(data)
	return err == nil && version != ""
}

// worktreeGit runs Git for the worktree at root, also in a hook, which exports these
// variables for its own worktree.
func worktreeGit(root string, args ...string) *exec.Cmd {
	command := exec.Command("git", slices.Concat([]string{"-C", root}, args)...)
	command.Env = slices.DeleteFunc(readOnlyGitEnvironment(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains([]string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"}, name)
	})
	return command
}
