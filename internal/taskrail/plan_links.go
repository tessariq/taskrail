package taskrail

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"

	"github.com/tessariq/taskrail/internal/repotx"
)

// unwritablePlanFiles names each file that the transaction of a task writer refuses, by
// the paths and the rule of that transaction. v0.4.0 wrote through links, so a plan can
// have them and still look valid to every reader (T-602).
func (s *Service) unwritablePlanFiles(tasks []*Task) Violations {
	files, err := writerConsumedPaths(s.paths, tasks)
	if err != nil {
		return nil // validateTasks reports the reference that is outside specs_dir.
	}
	files = append(files, repotx.Path{Kind: repotx.Managed, Reported: s.reportedStatePath(), Physical: s.paths.StateFile})
	root := physicalPath(s.paths.RepoRoot)
	var violations Violations
	for _, file := range files {
		if err := repotx.Inspect(root, file); err != nil {
			violation := newViolation(MachineCodeRepositoryInvalid, file.Reported, "%v", explainPlanLink(s.paths.RepoRoot, file.Physical, err))
			violation.leftToTx = true
			if !slices.Contains(violations.Messages(), violation.Message) { // Files can share a linked directory.
				violations = append(violations, violation)
			}
		}
	}
	return violations
}

// linksOfThePlan lists the links below the directories that the transaction of the upgrade
// reads completely, where it would refuse each of them, also one that is no file of the plan.
func (s *Service) linksOfThePlan() []string {
	var links []string
	for _, dir := range []string{filepath.Dir(s.paths.ConfigFile), s.paths.PlanningDir} {
		_ = filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
			if err == nil && entry.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
				links = append(links, relPath(s.paths.RepoRoot, name))
			}
			return nil // What cannot be read is left to the transaction.
		})
	}
	return links
}

// refuseUnwritablePlan stops an upgrade that would fail, or that later commands could not
// use, because of the files that they write or because of one of the possible links.
func (s *Service) refuseUnwritablePlan(tasks []*Task, links ...string) error {
	violations := s.unwritablePlanFiles(tasks)
	for _, name := range links {
		reported := func(violation MachineViolation) bool { return violation.Path != nil && *violation.Path == name }
		if link, linked := findPlanLink(s.paths.RepoRoot, name); linked && !slices.ContainsFunc(violations, reported) {
			violations = append(violations, newViolation(MachineCodeRepositoryInvalid, name, "%s", planLinkStep(link)))
		}
	}
	if len(violations) == 0 {
		return nil
	}
	return invalidCandidate(MachineCodeRepositoryInvalid, "correct what follows, and run the command again", ValidationResult{Violations: violations})
}

// explainPlanLink replaces the refusal of a path by the step that helps, if the reason is
// a link.
func explainPlanLink(root, target string, refusal error) error {
	if link, linked := findPlanLink(root, relPath(root, target)); linked {
		return errors.New(planLinkStep(link))
	}
	return refusal
}

func findPlanLink(root, name string) (skillLink, bool) {
	links := findSkillObstacles(root, []string{name}).links
	if len(links) == 0 {
		return skillLink{}, false
	}
	return links[0], true
}

// planLinkStep is in words, because Windows has several shells and two kinds of links.
func planLinkStep(link skillLink) string {
	return fmt.Sprintf("%s is a link to %q, which Taskrail does not accept there: delete only the link, and put a copy of what it led to in its place, if that exists",
		link.path, link.target)
}
