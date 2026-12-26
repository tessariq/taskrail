package main

import (
	"errors"
	"strings"

	"github.com/spf13/cobra"
	"github.com/tessariq/taskrail/internal/taskrail"
)

func newValidateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "validate",
		Short: "Validate Taskrail structure, state, and tasks",
		Args:  machineArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runCommand(cmd, func(svc *taskrail.Service) (commandResult, error) {
				result, err := svc.Validate()
				if err != nil {
					return commandResult{}, err
				}
				// An invalid repository is a completed report, not a failure to
				// produce one, so it stays a result envelope and gates.
				if !result.Valid {
					return commandResult{
						shape: "ValidateResult", value: result,
						text: renderInvalidState(result.Violations.Messages()), gate: errors.New("state invalid"),
					}, nil
				}
				return commandResult{shape: "ValidateResult", value: result, text: "state valid"}, nil
			})
		},
	}
	addMachineJSONFlag(cmd)
	return cmd
}

// renderInvalidState names every violation, because an operator sent here by a
// stopped loop needs the reasons (T-481). Violations quote repository text, so
// each one is escaped onto its own line.
func renderInvalidState(violations []string) string {
	var b strings.Builder
	b.WriteString("state invalid")
	for _, violation := range violations {
		b.WriteString("\n  - " + terminalSafe(violation))
	}
	return b.String()
}
