package main

import (
	"context"
	"fmt"
	"slices"

	"github.com/spf13/cobra"
	"github.com/tessariq/taskrail/internal/taskrail"
)

func serviceFromCmd(cmd *cobra.Command) (*taskrail.Service, error) {
	return taskrail.NewService(".")
}

// printGroupHelp is the RunE of a command that only groups subcommands. Cobra
// skips Args on a command without a RunE, so such a group would answer a mistyped
// subcommand with its help and a successful exit (T-490).
func printGroupHelp(cmd *cobra.Command, _ []string) error {
	return cmd.Help()
}

// printWarnings writes non-fatal signals to stderr, so they stay visible on a
// terminal without corrupting the machine-readable stdout an agent parses.
func printWarnings(cmd *cobra.Command, warnings []taskrail.Warning) {
	for _, warning := range warnings {
		fmt.Fprintln(cmd.ErrOrStderr(), warning.Message)
	}
}

// warnOnSkillSkew reports materialized skills the running binary did not write.
// It never gates: a repository Taskrail cannot even discover, or a skew read that
// fails, stays silent rather than turning an advisory signal into a command
// failure (specs/v0.4.0.md#version-skew-detection).
//
// It prints in machine mode too. The envelope's warning array is where an agent
// reads the advisory; stderr is where the human running the same invocation on a
// terminal sees it, and neither can contaminate the document on stdout.
func warnOnSkillSkew(cmd *cobra.Command) {
	printWarnings(cmd, ambientWarnings(cmd))
}

// warnBeforeRun reports every ambient advisory of a command that is about to run.
// Only here can a local plan report head drift: the companion excludes a command
// that refuses before storage discovery, as one does whose arguments cobra rejects.
// A refusal by the command itself comes later and carries the warning.
//
// Observing it before the command also settles the commands that change the state.
// An implicit bootstrap had no plan to drift, and `local promote --apply` keeps the
// warning about the plan it promoted.
func warnBeforeRun(cmd *cobra.Command, _ []string) {
	printWarnings(cmd, rememberAmbientWarnings(cmd, observeAmbientWarnings(cmd, warnsOnHeadDrift(cmd))))
}

// warnsOnHeadDrift asks the command contract, which exempts `local status`.
func warnsOnHeadDrift(cmd *cobra.Command) bool {
	entry, ok := taskrail.MachineCommandEntryFor(machineCommandPath(cmd), taskrail.MachineSurfaceStdout)
	return ok && slices.Contains(entry.Warnings, "local_head_drift")
}

// ambientWarningsKey addresses the advisories observed at repository discovery,
// held on the invocation's own context so nothing leaks between invocations in a
// single process.
type ambientWarningsKey struct{}

// ambientWarnings are the advisories that accompany every registry command after
// repository discovery rather than being raised by its own work.
//
// They are observed once and reused: the contract ties them to discovery, and a
// command whose own work resolves the skew — `init --with-skills --force` is the
// one that does — would otherwise report it on stderr before the refresh and
// omit it from the envelope published after, leaving one invocation's two
// channels contradicting each other.
func ambientWarnings(cmd *cobra.Command) []taskrail.Warning {
	if cached, ok := cmd.Context().Value(ambientWarningsKey{}).([]taskrail.Warning); ok {
		return cached
	}
	return rememberAmbientWarnings(cmd, observeAmbientWarnings(cmd, false))
}

func rememberAmbientWarnings(cmd *cobra.Command, warnings []taskrail.Warning) []taskrail.Warning {
	cmd.SetContext(context.WithValue(cmd.Context(), ambientWarningsKey{}, warnings))
	return warnings
}

// observeAmbientWarnings drops an observation that fails: the command that owns the
// damaged input reports it, and an advisory must not fail any other. A pending
// recovery drops them all.
func observeAmbientWarnings(cmd *cobra.Command, headDrift bool) []taskrail.Warning {
	svc, err := serviceFromCmd(cmd)
	if err != nil {
		return nil
	}
	warnings, _ := svc.SkillSkewWarnings(version)
	if headDrift {
		drift, _ := svc.LocalHeadDriftWarnings()
		warnings = append(warnings, drift...)
	}
	if err := svc.CheckRecovery(); err != nil {
		return nil
	}
	return warnings
}
