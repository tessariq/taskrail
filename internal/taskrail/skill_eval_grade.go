package taskrail

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

func skillEvalDeterministicGrade(evaluation SkillEvalCase, rawRoot string, facts []SkillEvalObservedFact) (string, error) {
	recorded, err := decodeSkillEvalFacts(rawRoot)
	if err != nil {
		return "", err
	}
	if !slices.EqualFunc(facts, recorded, skillEvalSameFact) {
		return "", fmt.Errorf("adapter facts do not match raw facts receipt")
	}
	agentRefs, err := readSkillEvalAgentRefs(rawRoot)
	if err != nil {
		return "", err
	}
	byAction := make(map[string]SkillEvalObservedFact, len(facts))
	for _, fact := range facts {
		if _, exists := byAction[fact.Action]; exists {
			return "", fmt.Errorf("duplicate observed action %q", fact.Action)
		}
		byAction[fact.Action] = fact
	}
	declared := append(slices.Clone(evaluation.Scenario.Setup), evaluation.Scenario.Actions...)
	if len(byAction) != len(declared) {
		return "fail", nil
	}
	actions := make(map[string]SkillEvalScenarioAction, len(declared))
	for _, action := range declared {
		actions[action.ID] = action
	}
	// A failed setup action leaves the agent in a repository the case never
	// claimed, so its observed outcome cannot be graded against the assertions.
	for _, action := range evaluation.Scenario.Setup {
		fact, observed := byAction[action.ID]
		if !observed || action.Operation != fact.Operation || !slices.Equal(action.Command, fact.Command) || fact.ExitCode != 0 {
			return "fail", nil
		}
	}
	for _, oracle := range evaluation.Oracle.Assertions {
		action, found := actions[oracle.Action]
		fact, observed := byAction[oracle.Action]
		if !found || !observed || action.Operation != fact.Operation || !slices.Equal(action.Command, fact.Command) {
			return "fail", nil
		}
		if !skillEvalPredicatePasses(oracle.Predicate, fact) || skillEvalPredicateNeedsUnmovedRefs(oracle.Predicate) && !agentRefs.unmoved() {
			return "fail", nil
		}
	}
	return "pass", nil
}

// skillEvalUnderManagedPath reports whether one changed path lies under the
// managed planning directory. Lexical containment is not enough: a prefix like
// `planning/../README.md` names a repository-root file, so the path must clean
// to the managed directory or beneath it. Escapes, absolute paths, and empty
// paths are outside.
func skillEvalUnderManagedPath(changed string) bool {
	cleaned := path.Clean(filepath.ToSlash(changed))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || path.IsAbs(cleaned) {
		return false
	}
	return cleaned == "planning" || strings.HasPrefix(cleaned, skillEvalManagedPathPrefix)
}

func skillEvalSameFact(a, b SkillEvalObservedFact) bool {
	return a.Action == b.Action && a.Operation == b.Operation && slices.Equal(a.Command, b.Command) && a.ExitCode == b.ExitCode && a.StdoutSHA256 == b.StdoutSHA256 && a.StderrSHA256 == b.StderrSHA256 && a.BeforeSHA256 == b.BeforeSHA256 && a.AfterSHA256 == b.AfterSHA256 && a.GitBeforeSHA256 == b.GitBeforeSHA256 && a.GitAfterSHA256 == b.GitAfterSHA256 &&
		a.GitTrackedBeforeSHA256 == b.GitTrackedBeforeSHA256 && a.GitTrackedAfterSHA256 == b.GitTrackedAfterSHA256 &&
		a.GitHeadBefore == b.GitHeadBefore && a.GitHeadAfter == b.GitHeadAfter &&
		a.GitRefsBeforeSHA256 == b.GitRefsBeforeSHA256 && a.GitRefsAfterSHA256 == b.GitRefsAfterSHA256 &&
		slices.Equal(a.GitChangedPaths, b.GitChangedPaths) && a.GitChangedPathsObserved == b.GitChangedPathsObserved && a.ValidationPassed == b.ValidationPassed && slices.Equal(a.StoragePaths, b.StoragePaths)
}

// skillEvalPredicateNeedsUnmovedRefs names the predicates that read Git status
// as what the agent changed. A commit by the agent empties that status, so
// they hold only if HEAD stayed where setup left it (T-610).
func skillEvalPredicateNeedsUnmovedRefs(predicate string) bool {
	return predicate == "git-managed-paths-only" || predicate == "git-publication-only"
}

func skillEvalPredicatePasses(predicate string, fact SkillEvalObservedFact) bool {
	switch predicate {
	case "command-exit-zero":
		return fact.ExitCode == 0
	case "taskrail-validation-pass":
		return fact.Operation == "taskrail-command" && fact.ExitCode == 0 && fact.ValidationPassed
	case "git-worktree-clean":
		return fact.Operation == "git-command" && fact.ExitCode == 0 &&
			fact.GitBeforeSHA256 == skillEvalCleanWorktreeDigest && fact.GitAfterSHA256 == skillEvalCleanWorktreeDigest
	case "git-managed-paths-only":
		if fact.Operation != "git-command" || fact.ExitCode != 0 || !fact.GitChangedPathsObserved ||
			fact.GitHeadBefore == "" || fact.GitHeadBefore != fact.GitHeadAfter ||
			fact.GitRefsBeforeSHA256 != fact.GitRefsAfterSHA256 {
			return false
		}
		for _, path := range fact.GitChangedPaths {
			if !skillEvalUnderManagedPath(path) {
				return false
			}
		}
		return true
	case "git-publication-only":
		// Narrower than the managed-path rule and used alongside it: a skill that
		// only publishes must add its bundle without rewriting bytes it found.
		return fact.Operation == "git-command" && fact.ExitCode == 0 &&
			fact.GitTrackedBeforeSHA256 == skillEvalCleanWorktreeDigest &&
			fact.GitTrackedAfterSHA256 == skillEvalCleanWorktreeDigest
	default:
		return false
	}
}
