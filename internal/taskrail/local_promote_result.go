package taskrail

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tessariq/taskrail/internal/durablefs"
	"github.com/tessariq/taskrail/internal/durabletx"
)

func localPromotionResult(files []localPromotionFile, ignore artifactIgnorePlan, skills localSkillPlan, excluded []LocalPromoteEntry, removed []string, withSkills bool) LocalPromoteResult {
	writes := make([]LocalPromoteEntry, 0, len(files)+2)
	writes = append(writes, LocalPromoteEntry{Path: markerRelPath(), Kind: writeKindConfig})
	for _, file := range files {
		writes = append(writes, LocalPromoteEntry{Path: file.Destination, Kind: file.Kind})
	}
	preserved := []LocalPromoteEntry{}
	ignoreEntry := LocalPromoteEntry{Path: gitignoreFile, Kind: writeKindConfig}
	if ignore.action == writeActionPreserve {
		preserved = append(preserved, ignoreEntry)
	} else {
		writes = append(writes, ignoreEntry)
	}
	slices.SortFunc(writes, func(a, b LocalPromoteEntry) int { return strings.Compare(a.Path, b.Path) })
	slices.SortFunc(excluded, func(a, b LocalPromoteEntry) int { return strings.Compare(a.Path, b.Path) })
	slices.Sort(removed)
	return LocalPromoteResult{SourceMode: string(StorageLocal), TargetMode: string(StorageCommitted), Writes: writes,
		Preserved: preserved, Excluded: excluded, RemovedExclusions: removed, Skills: localPromotionSkills(skills, withSkills),
		Validation: ValidationResult{Valid: true, Violations: Violations{}}}
}

func localPromotionSkills(skills localSkillPlan, withSkills bool) []LocalPromoteSkill {
	result := make([]LocalPromoteSkill, 0, len(skills.Destinations))
	for _, destination := range skills.Destinations {
		action := "absent"
		if destination.Present {
			action = "preserve_local"
			if withSkills {
				action = "promote"
			}
		}
		result = append(result, LocalPromoteSkill{Path: destination.Path, Action: action})
	}
	slices.SortFunc(result, func(a, b LocalPromoteSkill) int { return strings.Compare(a.Path, b.Path) })
	return result
}

// planPromotionIgnore is init's decision for the committed target. The durable
// transaction refuses a file that is hard-linked or stands beside a case alias,
// which init can handle, so planning settles that here and preview and apply agree.
func (s *Service) planPromotionIgnore() (artifactIgnorePlan, error) {
	ignore, err := s.localPromotionCommittedService().planArtifactIgnore()
	if err != nil || !ignore.bindable {
		return ignore, err
	}
	if _, err := durablefs.ObserveRoot(s.paths.WorktreeRoot, gitignoreFile); err != nil {
		if ignore.action != writeActionPreserve {
			return artifactIgnorePlan{}, WithMachineErrorCode(MachineCodePathBlocked,
				fmt.Errorf("cannot write %s: %w; add the line %s to it by hand and run the command again", gitignoreFile, err, s.artifactsIgnoreEntry()))
		}
		ignore.bindable = false
	}
	return ignore, nil
}

// localPromotionIgnoreMembers publishes the artifacts rule with the promotion.
// A .gitignore that is kept as it is stays bound as consumed, so an edit during
// the transaction is noticed. Skill-only promotion has no plan, and a linked file
// that already has the rule cannot be bound; neither takes part.
func localPromotionIgnoreMembers(ignore artifactIgnorePlan) ([]durabletx.Member, []durabletx.Path) {
	switch {
	case !ignore.bindable:
		return nil, nil
	case ignore.action == writeActionPreserve:
		return nil, []durabletx.Path{{Kind: durabletx.Worktree, Reported: gitignoreFile, Path: gitignoreFile}}
	default:
		return []durabletx.Member{{Kind: durabletx.Worktree, Reported: gitignoreFile, Path: gitignoreFile, Content: ignore.candidate}}, nil
	}
}
