package taskrail

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
)

// parallelSource is one look at the source repository of a batch. A part that
// could not be read counts neither as changed nor as unchanged (T-470).
type parallelSource struct {
	git     *LoopGitSnapshot // nil if it could not be read
	changed []string         // the parts that differ from the frozen preflight
	unread  []string         // the parts that could not be read, each with its error
}

func (p parallelSource) unchanged() bool { return len(p.unread) == 0 && len(p.changed) == 0 }

func (p parallelSource) err() error {
	if len(p.unread) == 0 {
		return nil
	}
	return errors.New(strings.Join(p.unread, "; "))
}

func (s *Service) observeParallelSource(ctx context.Context, snapshot LoopPreflightSnapshot) parallelSource {
	source, _ := rereadInterrupted(ctx, func() (parallelSource, error) {
		var source parallelSource
		compare := func(part string, err error, observed, frozen any) {
			if err != nil {
				source.unread = append(source.unread, part+": "+err.Error())
			} else if !reflect.DeepEqual(observed, frozen) {
				source.changed = append(source.changed, part)
			}
		}
		inputs, err := loopInputBytes(s.paths)
		compare("planning inputs", err, inputs, snapshot.Inputs())
		git, err := loopGitSnapshot(s.paths.WorktreeRoot, s.paths.GitDir)
		compare("Git state", err, git, snapshot.Git())
		if err == nil {
			source.git = &git
		}
		configs, err := loopGitConfigSnapshot(s.paths.GitDir, s.paths.GitCommonDir)
		compare("Git configuration", err, configs, snapshot.GitConfig())
		return source, source.err()
	})
	return source
}

// reportParallelSource takes the last look at the source of a batch. What it can
// read replaces the Git values of an earlier look. It repeats no violation.
func (s *Service) reportParallelSource(ctx context.Context, snapshot LoopPreflightSnapshot, diagnostic *LoopDiagnostic) {
	s.recordParallelSource(ctx, snapshot, diagnostic, s.observeParallelSource(ctx, snapshot), "at the end of the batch")
}

func (s *Service) recordParallelSource(ctx context.Context, snapshot LoopPreflightSnapshot, diagnostic *LoopDiagnostic, source parallelSource, when string) {
	s.recordParallelSourceGit(ctx, snapshot, diagnostic, source, when)
	diagnostic.addMutationOnce("source_drift", "source repository found changed "+when+": ", source.changed...)
}

// recordParallelSourceGit leaves a change to the caller, which may know its cause.
func (s *Service) recordParallelSourceGit(ctx context.Context, snapshot LoopPreflightSnapshot, diagnostic *LoopDiagnostic, source parallelSource, when string) {
	if source.git != nil {
		diagnostic.Git = s.observedLoopGitDiagnostic(ctx, snapshot, *source.git)
	} else {
		diagnostic.Git.markUnread()
	}
	diagnostic.addMutationOnce("postflight_evidence_missing", "could not read the source repository "+when+": ", source.unread...)
}

// addMutationOnce keeps one violation per code. A later look adds only the details
// that the violation does not name yet. Without details it adds nothing.
func (d *LoopDiagnostic) addMutationOnce(code, when string, details ...string) {
	index := slices.IndexFunc(d.MutationViolations, func(violation MachineViolation) bool { return violation.Code == code })
	if index >= 0 {
		details = slices.DeleteFunc(slices.Clone(details), func(detail string) bool {
			return strings.Contains(d.MutationViolations[index].Message, detail)
		})
	}
	if len(details) == 0 {
		return
	}
	message := when + strings.Join(details, "; ")
	if index >= 0 {
		d.MutationViolations[index].Message += "; " + message
		return
	}
	d.MutationViolations = append(d.MutationViolations, MachineViolation{Code: code, Message: message})
}

// validateParallelSource validates the source as the batch left it and reports the
// next allowed task there. A task of the batch never counts: if unpublished, it is
// pending, and after a remote merge the source still lists it as todo (T-441).
func (s *Service) validateParallelSource(ctx context.Context, diagnostic *LoopDiagnostic) {
	diagnostic.Validation = loopValidation(s.loopPostflightValidation())
	selection, err := rereadInterrupted(ctx, func() (TaskLoopSelectionResult, error) {
		return s.taskLoopSelectOutside(diagnostic.Parallel.Plan.Frontier)
	})
	diagnostic.RemainingTask = selection.SelectedTask
	// Without this, a source that became unreadable since would look like one
	// without remaining work.
	switch {
	case !diagnostic.Validation.Valid:
	case err != nil:
		diagnostic.Validation = loopValidation(ValidationResult{Violations: []string{err.Error()}})
	case selection.Action == "invalid":
		diagnostic.Validation = LoopValidation{Violations: selection.Violations}
	}
}

func (s *Service) observedLoopGitDiagnostic(ctx context.Context, snapshot LoopPreflightSnapshot, git LoopGitSnapshot) LoopGitDiagnostic {
	ref := git.Ref
	if git.Detached { // name the frozen ref, as sequential diagnostics do
		ref = snapshot.Git().Ref
	}
	descendant, commits := s.rereadLoopHistory(ctx, snapshot.Git().Head, git.Head)
	return LoopGitDiagnostic{Ref: ref, HeadBefore: snapshot.Git().Head, HeadAfter: git.Head, Clean: git.Clean, Descendant: descendant, Commits: commits}
}
