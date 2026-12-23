package taskrail

import "errors"

// errParallelChildAbandoned stops the batch: an escaped process may still write
// to the shared integration clone, so no rollback there can be trusted (T-431).
var errParallelChildAbandoned = errors.New("child output pipes were still held after its deadline or an interrupt; a process may still be writing to the integration clone")

// recordParallelIntegrationFailure records why a candidate was not integrated.
// It returns the batch violations and whether the clone is unsafe to reuse.
func recordParallelIntegrationFailure(worker *ParallelWorker, err error) ([]MachineViolation, bool) {
	batch := []MachineViolation{}
	abandoned := errors.Is(err, errParallelChildAbandoned)
	if errors.Is(err, errLoopGitConfigChanged) {
		violation := parallelViolation("git_config_changed", "parallel integration child changed Git configuration")
		worker.Violations = append(worker.Violations, violation)
		batch = append(batch, violation)
		if !abandoned {
			worker.Outcome = "invalid_postflight"
			return batch, false
		}
	}
	worker.Outcome = "integration_failed"
	worker.Violations = append(worker.Violations, parallelViolation("integration_failed", err.Error()))
	if errors.Is(err, errParallelCheckRollback) || (worker.Check != nil && len(worker.Check.Evidence.MutationViolations) != 0) {
		// A reset cannot restore arbitrary untracked files, refs, or Git
		// configuration. Do not assess another candidate on these inputs.
		return append(batch, parallelViolation("check_mutation", "integration check mutated repository state; batch stopped after rollback")), true
	}
	if abandoned {
		return append(batch, parallelViolation("integration_failed", "batch stopped: "+errParallelChildAbandoned.Error())), true
	}
	return batch, false
}
