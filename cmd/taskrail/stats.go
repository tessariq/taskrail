package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/tessariq/taskrail/internal/taskrail"
)

func newStatsCmd() *cobra.Command {
	var format string
	var activeSpec bool
	cmd := &cobra.Command{
		Use:   "stats",
		Short: "Report aggregate tracked-work statistics (read-only)",
		Args:  machineArgs(cobra.NoArgs),
		Long: "Print detailed aggregate statistics computed snapshot-only from the " +
			"current task files and STATE.md: counts and percentages by status, the " +
			"blocked ratio and recorded-blocker count, spec-coverage with a per-area " +
			"breakdown, and dependency shape (unmet dependencies, longest chain). " +
			"Taskrail keeps no event log, so stats reports the current distribution, " +
			"not historical trends. With --format dot|mermaid it instead exports the " +
			"task dependency DAG as Graphviz DOT or Mermaid text for external " +
			"rendering. Never writes STATE.md or task files.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			// The graph export is exact text for an external renderer, not a
			// machine document, so the flag conflict is settled before any
			// repository work rather than after a discovery failure.
			if format != "" {
				return runStatsGraph(cmd, format, activeSpec)
			}
			return runCommand(cmd, func(svc *taskrail.Service) (commandResult, error) {
				var stats taskrail.StatsReport
				var err error
				if activeSpec {
					stats, err = svc.StatsForActiveSpec()
				} else {
					stats, err = svc.Stats()
				}
				if err != nil {
					return commandResult{}, err
				}
				return commandResult{shape: "StatsResult", value: stats, text: renderStatsText(stats)}, nil
			})
		},
	}
	addMachineJSONFlag(cmd)
	cmd.Flags().StringVar(&format, "format", "", "export the dependency DAG instead of stats: dot or mermaid")
	cmd.Flags().BoolVar(&activeSpec, "active-spec", false, "report only tasks assigned to the active spec, retaining dependency context")
	return cmd
}

func runStatsGraph(cmd *cobra.Command, format string, activeSpec bool) error {
	if machineJSONRequested(cmd) {
		return publishMachineError(cmd, invalidArgumentsf("--format and --json are mutually exclusive"), nil)
	}
	svc, err := serviceFromCmd(cmd)
	if err != nil {
		return err
	}
	if _, svc, err = bootstrapLocalForCommand(cmd, svc); err != nil {
		return err
	}
	var graph string
	if activeSpec {
		graph, err = svc.ActiveSpecDependencyGraph(format)
	} else {
		graph, err = svc.DependencyGraph(format)
	}
	if err != nil {
		return err
	}
	if err := svc.CheckRecovery(); err != nil {
		return err
	}
	_, err = fmt.Fprint(cmd.OutOrStdout(), graph)
	return err
}

// renderStatsText builds the human-readable statistics table.
func renderStatsText(r taskrail.StatsReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "tasks: %d total\n", r.TotalTasks)
	for _, s := range r.Statuses {
		fmt.Fprintf(&b, "  %-12s %d (%s)\n", s.Status, s.Count, formatPercent(s.Percent))
	}
	fmt.Fprintf(&b, "blocked ratio: %s; %d task(s) with recorded blockers\n",
		formatPercent(r.BlockedRatio*100), r.RecordedBlockerCount)
	b.WriteString(renderStatsCoverage(r.Coverage))
	b.WriteString(renderAreaAnchorIssueHint(r.Coverage.AreaAnchorIssueCount))
	fmt.Fprintf(&b, "dependencies: %d task(s) with unmet dependencies, longest chain %d\n",
		r.Dependencies.UnmetDependencyTaskCount, r.Dependencies.LongestChain)

	last := r.LastVerificationResult
	if last == "" {
		last = "none"
	}
	fmt.Fprintf(&b, "last verification: %s", last)
	if r.Scope != nil {
		b.WriteString("\n")
		fmt.Fprintf(&b, "scope: active_spec - %s; %d subject task(s), %d excluded, %d dependency-context task(s)\n",
			r.Scope.ActiveSpecPath, r.Scope.SubjectTaskCount, r.Scope.ExcludedTaskCount, r.Scope.DependencyContextTaskCount)
		fmt.Fprintf(&b, "spec_ref issues: %d malformed subject, %d malformed ledger\n",
			r.Scope.MalformedSubjectCount, r.Scope.MalformedLedgerCount)
		for _, issue := range r.Scope.SpecRefIssues {
			fmt.Fprintf(&b, "  %s | %s | %s\n", issue.TaskID, issue.SpecRef, issue.Classification)
		}
		return strings.TrimRight(b.String(), "\n")
	}
	return b.String()
}

// areaStateMark labels an area's three-state coverage: uncovered (no linked
// task), decomposed (linked but open work remains), or implemented (every
// linked task completed).
func areaStateMark(a taskrail.CoverageArea) string {
	switch {
	case a.Implemented:
		return "implemented"
	case a.Covered:
		return "decomposed"
	default:
		return "uncovered"
	}
}

// renderStatsCoverage renders the coverage headline plus a per-area breakdown.
// The percentage is "N/A" when the active spec has no coverable areas.
func renderStatsCoverage(c taskrail.StatsCoverage) string {
	var b strings.Builder
	if c.DecompositionPercent == nil {
		b.WriteString("coverage: N/A (no coverable areas)\n")
		b.WriteString("implementation: N/A (no coverable areas)\n")
	} else {
		fmt.Fprintf(&b, "coverage: %s (%d/%d areas)\n",
			formatPercent(*c.DecompositionPercent), c.CoveredAreas, c.CoverableAreas)
		fmt.Fprintf(&b, "implementation: %s (%d/%d areas)\n",
			formatPercent(*c.ImplementationPercent), c.ImplementedAreas, c.CoverableAreas)
	}
	for _, area := range c.Areas {
		fmt.Fprintf(&b, "  %-11s %s\n", areaStateMark(area), area.Anchor)
	}
	return b.String()
}
