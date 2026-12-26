package main

import "github.com/spf13/cobra"

// newRootCmd builds the command tree for one invocation. The flag-error handler
// needs the arguments too, and cobra does not expose the ones it was given.
func newRootCmd(args []string) *cobra.Command {
	cmd := &cobra.Command{
		Use:           "taskrail",
		Short:         "Deterministic execution harness for repo-native tracked work",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		// Skill skew and local head drift are reported before the command runs, not
		// after, so they are still visible when the command fails — a skill written by
		// a newer binary fails exactly at the point of use, and the skew is the
		// explanation.
		PersistentPreRun: warnBeforeRun,
	}
	cmd.SetVersionTemplate("{{.Version}}\n")
	// A rejected flag is an argument failure of an already-selected command, so
	// a machine invocation gets its error envelope rather than prose-only stderr.
	cmd.SetFlagErrorFunc(flagErrorPublisher(args))
	cmd.SetArgs(args)

	cmd.AddCommand(
		newInitCmd(),
		newRetrofitCmd(),
		newValidateCmd(),
		newRepairCmd(),
		newCoverageCmd(),
		newStatusCmd(),
		newStatsCmd(),
		newNextCmd(),
		newStartCmd(),
		newCompleteCmd(),
		newBlockCmd(),
		newUnblockCmd(),
		newVerifyCmd(),
		newTaskCmd(),
		newSpecCmd(),
		newPromptCmd(),
		newReviewCmd(),
		newLockCmd(),
		newRecoverCmd(),
		newImportCmd(),
		newLocalCmd(),
		newLoopCmd(),
		newVersionCmd(),
	)

	// Cobra adds this group only while executing, and without a RunE.
	cmd.InitDefaultCompletionCmd()
	for _, sub := range cmd.Commands() {
		if sub.Name() == "completion" {
			sub.Args, sub.RunE = machineArgs(cobra.NoArgs), printGroupHelp
		}
	}

	return cmd
}
