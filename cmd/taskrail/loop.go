package main

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/tessariq/taskrail/internal/taskrail"
)

const loopLongHelp = "Select tracked work deterministically and execute it: the default " +
	"invocation launches one fresh external child process per selected task, " +
	"writes the rendered prompt to its stdin, and validates the repository " +
	"state that child leaves behind. Use --dry-run for the preview-only " +
	"mode, which accepts no child command and reports the selected task and " +
	"rendered prompt without launching one. Only --dry-run accepts --json, and it " +
	"refuses --result-file. " +
	"Execution inside the Taskrail source checkout is unsupported.\n\n" +
	"--check names an optional caller-owned read-only executable gate " +
	"for sequential runs: after each delivered completed pass it runs " +
	"once with no arguments or shell, using --timeout and the caller " +
	"environment. Failure stops without resetting the delivered commit.\n\n" +
	"Effective parallel widths above one require --check. Each replayed " +
	"candidate must pass repository validation before its integration commit " +
	"and the check after it, and a final check follows the aggregate " +
	"child on the same head before local publication. Failed candidates " +
	"roll back; mutating checks, unverified rollbacks, and processes that " +
	"may still be running stop the batch fail-closed. Effective width " +
	"is min(--parallel, --max-iterations), not eligible-frontier size. " +
	"A parallel invocation runs exactly one frontier, so --max-iterations " +
	"must not exceed a --parallel value above one. " +
	"Parallel --delivery review is unsupported unless explicitly enabled " +
	"with --review-protocol checked-combined-v1. That protocol requires a " +
	"cooperating schema-2 adapter; it publishes one combined " +
	"change only after the aggregate and final check, using an exact-head " +
	"conditional fast-forward. Executing review delivery always requires " +
	"--timeout and --result-file. Errors about a missing check or about these " +
	"two flags take precedence over the unsupported refusal.\n\n" +
	"--parallel above one and --delivery review are experimental in v0.5. " +
	"--parallel greater than one runs that many isolated workers " +
	"concurrently in private repository clones, and requires committed " +
	"storage in a clean, attached worktree. Under the default " +
	"--delivery local, Taskrail replays each successful candidate as one " +
	"integration commit in a separate integration clone and, only after the " +
	"aggregate gate passes, fast-forwards the attached branch and worktree " +
	"to the integrated head; it never pushes, merges, or opens pull " +
	"requests itself. Under --delivery review, publishing, opening, and " +
	"merging changes is performed by the caller-owned --review-adapter " +
	"executable that Taskrail invokes.\n\n" +
	"A --workspace-root must belong to you, give no access to others " +
	"(chmod 700), and have no symbolic link in its path. With " +
	"--keep-workspaces failure, unpublished work stays in a worker or " +
	"integration workspace; with never, all workspaces are deleted and " +
	"unpublished work can be lost. " +
	"At an effective width of one, " +
	"--workspace-root, --clone-depth, --keep-workspaces, --delivery, " +
	"--review-adapter, and --review-protocol are refused.\n\n" +
	"Without --timeout, a child that hangs blocks the loop until you " +
	"interrupt it. --max-review-rounds only changes the limit that the prompt " +
	"gives the agent; Taskrail does not count reviews. A replacement prompt is " +
	"refused without --allow-prompt-override-sha256."

func newLoopCmd() *cobra.Command {
	var input taskrail.LoopInvocation
	var maxReviewRounds int
	var timeout time.Duration
	parallel := loopIntFlag{target: &input.Parallel}
	workspaceRoot := loopStringFlag{target: &input.WorkspaceRoot}
	cloneDepth := loopStringFlag{target: &input.CloneDepth}
	keepWorkspaces := loopStringFlag{target: &input.KeepWorkspaces}
	delivery := loopStringFlag{target: &input.Delivery}
	reviewAdapter := loopStringFlag{target: &input.ReviewAdapter}
	reviewProtocol := loopStringFlag{target: &input.ReviewProtocol}
	check := loopStringFlag{target: &input.Check}
	refuseRepeated := func() error {
		for _, flag := range []struct {
			name  string
			count int
		}{{"--parallel", parallel.count}, {"--workspace-root", workspaceRoot.count}, {"--clone-depth", cloneDepth.count}, {"--keep-workspaces", keepWorkspaces.count}, {"--delivery", delivery.count}, {"--review-adapter", reviewAdapter.count}, {"--review-protocol", reviewProtocol.count}, {"--check", check.count}} {
			if flag.count > 1 {
				return invalidArgumentsf("loop flag %s is repeated", flag.name)
			}
		}
		return nil
	}
	cmd := &cobra.Command{
		Use:   "loop [flags] -- <command> <args...>",
		Short: "Run deterministic unattended task execution",
		Long:  loopLongHelp,
		Args:  machineArgs(cobra.ArbitraryArgs),
		// Replaces the hook of the root command, whose warnings go to stderr.
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			if !input.DryRun {
				surviveClosedOutput()
				interruptOnHangup(cmd)
			}
			warnBeforeRun(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			captureLoopInput(cmd, &input, maxReviewRounds, timeout, args)
			// Not in Args or PreRunE, which cannot publish to --result-file (T-483).
			refusal := taskrail.ValidateLoopInvocation(input)
			if refusal == nil {
				refusal = refuseRepeated()
			}
			if refusal == nil {
				refusal = refuseLoopMode(cmd, input)
			}
			if !input.DryRun && input.ResultFile != "" {
				return runLoopWithResultFile(cmd, input, refusal)
			}
			if refusal != nil {
				return publishMachineError(cmd, refusal, nil)
			}
			if !input.DryRun {
				if _, err := taskrail.ResolveLoopArguments(input); err != nil {
					return err
				}
			}
			return runCommand(cmd, func(svc *taskrail.Service) (commandResult, error) {
				if !input.DryRun {
					report, err := svc.LoopExecute(cmd.Context(), input)
					if err != nil {
						return commandResult{}, err
					}
					// runCommand then returns only the recovery error, without the text.
					if recordLoopRecovery(&report, svc.CheckRecovery()) {
						fmt.Fprintln(cmd.OutOrStdout(), renderLoopDiagnostic(report))
					}
					return commandResult{shape: "LoopDiagnostic", value: report, text: renderLoopDiagnostic(report), gate: loopDiagnosticGate(report)}, nil
				}
				report, err := svc.LoopDryRun(input)
				if err != nil {
					return commandResult{}, err
				}
				return commandResult{shape: "LoopDryRunResult", value: report, text: renderLoopDryRun(report), gate: loopDryRunGate(report)}, nil
			})
		},
	}
	cmd.Flags().BoolVar(&input.DryRun, "dry-run", false, "report the selected task without launching a child")
	cmd.Flags().IntVar(&input.MaxIterations, "max-iterations", 1, "maximum tasks to run")
	input.Parallel, input.CloneDepth, input.KeepWorkspaces, input.Delivery = 1, "1", "failure", "local"
	cmd.Flags().Var(&parallel, "parallel", "concurrently executed isolated tasks; experimental above one")
	cmd.Flags().Var(&workspaceRoot, "workspace-root", "existing private directory outside the repository for parallel workspaces; always refused on Windows (default the temporary directory of the system)")
	cmd.Flags().Var(&cloneDepth, "clone-depth", "parallel clone depth or full")
	cmd.Flags().Var(&keepWorkspaces, "keep-workspaces", "parallel workspaces to keep: never, failure, or always")
	cmd.Flags().Var(&delivery, "delivery", "parallel delivery mode: local or review; review is experimental")
	cmd.Flags().Var(&reviewAdapter, "review-adapter", "caller-owned review delivery adapter (required for --delivery review)")
	cmd.Flags().Var(&reviewProtocol, "review-protocol", "opt into checked-combined-v1 review delivery")
	cmd.Flags().Var(&check, "check", "caller-owned read-only gate executable (required for effective parallel width >1)")
	cmd.Flags().StringVar(&input.AllowPromptOverrideSHA256, "allow-prompt-override-sha256", "", "authorize an exact replacement prompt template")
	cmd.Flags().IntVar(&maxReviewRounds, "max-review-rounds", 0, "override implementation review rounds, 1 or 2 (default implementation_review_max_rounds in .taskrail/config.yml, 1 unless changed)")
	cmd.Flags().DurationVar(&timeout, "timeout", 0, "separate time limit for each child, check, and review adapter call (required for --delivery review)")
	cmd.Flags().StringVar(&input.ResultFile, "result-file", "", "publish the terminal machine envelope to a new file outside the repository (required for --delivery review)")
	addMachineJSONFlag(cmd)
	return cmd
}

// surviveClosedOutput makes a write to a closed stdout or stderr fail instead of
// ending the process, which would leave the lock and no result file (T-554). It
// lasts until the process exits, so that the final report cannot end it either.
// signal.Ignore would do the same, but every child would inherit it.
func surviveClosedOutput() {
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
}

// interruptOnHangup makes a closed terminal end the loop like Ctrl-C, where the
// signal would leave the lock and no result file (T-570). It lasts until the
// process exits, because closing a terminal can send the signal more than once.
// nohup makes the loop ignore the signal, and registering it would undo that.
func interruptOnHangup(cmd *cobra.Command) {
	if signal.Ignored(syscall.SIGHUP) {
		return
	}
	ctx, _ := signal.NotifyContext(cmd.Context(), syscall.SIGHUP)
	cmd.SetContext(ctx)
}

// refuseLoopMode rejects what belongs to the other mode: a dry run launches no
// child, and the streamed output of a child leaves no room for an envelope.
func refuseLoopMode(cmd *cobra.Command, input taskrail.LoopInvocation) error {
	if input.DryRun && len(input.Child) != 0 {
		return invalidArgumentsf("loop --dry-run does not accept a child command")
	}
	if !input.DryRun && machineJSONRequested(cmd) {
		return invalidArgumentsf("loop execution does not support --json")
	}
	return nil
}

func captureLoopInput(cmd *cobra.Command, input *taskrail.LoopInvocation, maxReviewRounds int, timeout time.Duration, args []string) {
	if cmd.Flags().Changed("max-review-rounds") {
		input.MaxReviewRounds = &maxReviewRounds
	}
	if cmd.Flags().Changed("timeout") {
		input.Timeout = &timeout
	}
	input.Child = args
	input.WorkspaceRootSet = cmd.Flags().Changed("workspace-root")
	input.CloneDepthSet = cmd.Flags().Changed("clone-depth")
	input.KeepWorkspacesSet = cmd.Flags().Changed("keep-workspaces")
	input.DeliverySet = cmd.Flags().Changed("delivery")
	input.ReviewAdapterSet = cmd.Flags().Changed("review-adapter")
	input.ReviewProtocolSet = cmd.Flags().Changed("review-protocol")
	input.CheckSet = cmd.Flags().Changed("check")
	input.ResultFileSet = cmd.Flags().Changed("result-file")
	input.AllowPromptOverrideSet = cmd.Flags().Changed("allow-prompt-override-sha256")
}

// refuseLoopGit runs the loop's own refusal before the implicit bootstrap, which
// would already have written to the source (T-478).
func refuseLoopGit(cmd *cobra.Command, svc *taskrail.Service) error {
	parallel, err := cmd.Flags().GetInt("parallel")
	if err != nil {
		return err
	}
	iterations, err := cmd.Flags().GetInt("max-iterations")
	if err != nil {
		return err
	}
	check := cmd.Flags().Lookup("check").Value.String()
	return svc.RefuseLoopGit(taskrail.LoopInvocation{Parallel: parallel, MaxIterations: iterations, Check: check})
}

// rejectedLoopResultFile returns the destination that args, whose flags were
// rejected, give for publishing the refusal. A flag may have taken the first `--`
// as its value, as in `--timeout -- agent`, and then the arguments behind it could
// be the child's, so there is a destination only if they make no difference.
func rejectedLoopResultFile(cmd *cobra.Command, args []string) (string, bool) {
	path, ok := givenResultFile(givenFlagValues(cmd, args))
	if end := slices.Index(args, "--"); end >= 0 {
		pathBefore, okBefore := givenResultFile(givenFlagValues(cmd, args[:end]))
		ok = ok && okBefore && path == pathBefore
	}
	return path, ok
}

// givenResultFile returns the last destination given. There is none for a dry run
// or a malformed --dry-run, which may have been meant as one.
func givenResultFile(given map[string][]string) (string, bool) {
	dryRun := false
	for _, value := range given["dry-run"] {
		var err error
		if dryRun, err = strconv.ParseBool(value); err != nil {
			return "", false
		}
	}
	paths := given["result-file"]
	if dryRun || len(paths) == 0 {
		return "", false
	}
	return paths[len(paths)-1], true
}

// runLoopWithResultFile publishes refusal, an argument refusal the caller already
// found, only after it has validated the destination, whose own refusal goes first.
func runLoopWithResultFile(cmd *cobra.Command, input taskrail.LoopInvocation, refusal error) error {
	invalidForm := refusal != nil
	// failDestination reports an unusable destination without hiding the refusal
	// that could not be written to it. The contract of stdout has no code for a
	// destination, so --json still describes the refusal there.
	failDestination := func(err error) error {
		if refusal != nil {
			err = fmt.Errorf("%w (the loop had already refused: %v)", err, refusal)
		}
		if invalidForm {
			err = errors.Join(err, writeMachineError(cmd, refusal, nil))
		}
		return err
	}
	result, err := taskrail.PrepareLoopResultFile(input.ResultFile)
	if err != nil {
		return failDestination(err)
	}
	if !invalidForm {
		_, refusal = taskrail.ResolveLoopArguments(input)
	}
	svc, err := serviceFromCmd(cmd)
	if err != nil {
		if blockedErr := result.ValidateOutsideUndiscovered("."); blockedErr != nil {
			return failDestination(fmt.Errorf("%w (Taskrail also could not load the repository: %v)", blockedErr, err))
		}
		if refusal == nil {
			refusal = err
		}
	} else if err := svc.ValidateLoopResultFile(result); err != nil {
		return failDestination(err)
	}
	if refusal != nil {
		if publishErr := publishLoopResultFile(cmd, result, nil, refusal, nil); publishErr != nil {
			return failDestination(publishErr)
		}
		if invalidForm {
			return publishMachineError(cmd, refusal, nil)
		}
		return refusal
	}
	warnings, svc, err := bootstrapLocalForCommand(cmd, svc)
	if err != nil {
		if publishErr := publishLoopResultFile(cmd, result, nil, err, warnings); publishErr != nil {
			return publishErr
		}
		return err
	}
	report, executeErr := svc.LoopExecuteWithPreparedResultFile(cmd.Context(), input, result)
	if executeErr == nil {
		executeErr = loopDiagnosticGate(report)
	}
	recoveryErr := svc.CheckRecovery()
	if recordLoopRecovery(&report, recoveryErr) {
		executeErr = loopDiagnosticGate(report)
	} else if recoveryErr != nil {
		executeErr = recoveryErr
	}
	publishErr := publishLoopResultFile(cmd, result, &report, executeErr, warnings)
	// A refusal has no diagnostic. A failed publication leaves the terminal as
	// the only place for the one that exists (T-473).
	if report.Outcome != "" {
		fmt.Fprintln(cmd.OutOrStdout(), renderLoopDiagnostic(report))
	}
	if publishErr != nil {
		return publishErr
	}
	return executeErr
}

// recordLoopRecovery makes a pending recovery the outcome of a loop that has
// evidence to keep, and reports whether it did. The violation keeps the outcome
// and advice it replaces, which may say not to retry or that work was removed
// (T-473, T-470). Without evidence the recovery alone is the refusal, so it clears
// the report. A nil recoveryErr changes nothing.
func recordLoopRecovery(report *taskrail.LoopDiagnostic, recoveryErr error) bool {
	if recoveryErr == nil {
		return false
	}
	if report.LastIteration == nil && report.Parallel == nil && len(report.MutationViolations) == 0 {
		*report = taskrail.LoopDiagnostic{}
		return false
	}
	report.MutationViolations = append(report.MutationViolations, taskrail.MachineViolation{Code: taskrail.MachineCodeRecoveryPending,
		Message: fmt.Sprintf("%v; the loop itself ended with %s: %s", recoveryErr, report.Outcome, report.NextAction)})
	report.Outcome = "invalid_postflight"
	report.NextAction = "Inspect recovery state and any completed child before another loop invocation."
	return true
}

func publishLoopResultFile(cmd *cobra.Command, result *taskrail.LoopResultFile, report *taskrail.LoopDiagnostic, cause error, warnings []taskrail.Warning) error {
	document, err := taskrail.EncodeLoopResultFileDocument(report, cause, envelopeWarnings(cmd, warnings))
	if err != nil {
		if cause != nil {
			err = fmt.Errorf("%w (the outcome of the loop was: %v)", err, cause)
		}
		return taskrail.WithMachineErrorCode("result_file_publish_failed", fmt.Errorf("encode result file: %w", err))
	}
	if err := result.Publish(document); err != nil {
		var recoveryErr error
		if report != nil && report.Parallel != nil && len(report.Parallel.Delivery.Operations) != 0 {
			_, recoveryErr = fmt.Fprintf(cmd.ErrOrStderr(), "\nTASKRAIL_LOOP_RESULT_RECOVERY_BEGIN\n%s\nTASKRAIL_LOOP_RESULT_RECOVERY_END\n", document)
			if recoveryErr != nil {
				recoveryErr = fmt.Errorf("write result recovery document: %w", recoveryErr)
			}
		}
		return taskrail.WithMachineErrorCode("result_file_publish_failed", errors.Join(fmt.Errorf("publish result file: %w", err), recoveryErr))
	}
	return nil
}

type loopIntFlag struct {
	target *int
	count  int
}

func (f *loopIntFlag) String() string { return strconv.Itoa(*f.target) }
func (f *loopIntFlag) Set(value string) error {
	n, err := strconv.Atoi(value)
	if err != nil {
		return err
	}
	*f.target, f.count = n, f.count+1
	return nil
}
func (f *loopIntFlag) Type() string { return "int" }

type loopStringFlag struct {
	target *string
	count  int
}

func (f *loopStringFlag) String() string { return *f.target }
func (f *loopStringFlag) Set(value string) error {
	*f.target, f.count = value, f.count+1
	return nil
}
func (f *loopStringFlag) Type() string { return "string" }

func loopDiagnosticGate(report taskrail.LoopDiagnostic) error {
	if report.Outcome == "no_work" || report.Outcome == "iteration_limit" || report.Outcome == "batch_pass" {
		return nil
	}
	return taskrail.WithMachineErrorCode(report.Outcome, fmt.Errorf("loop stopped after %s", report.Outcome))
}

func loopDryRunGate(report taskrail.LoopDryRunResult) error {
	if report.Action == "invalid" {
		return fmt.Errorf("loop dry-run is invalid: %s", report.Reason)
	}
	return nil
}

func renderLoopDryRun(report taskrail.LoopDryRunResult) string {
	text := fmt.Sprintf("action:%s reason:%s", report.Action, report.Reason)
	if report.SelectedTask != nil {
		text = fmt.Sprintf("action:%s task:%s reason:%s", report.Action, report.SelectedTask.TaskID, report.Reason)
	}
	if report.Check != nil {
		text += fmt.Sprintf(" check:%s sha256:%s", report.Check.Path, report.Check.SHA256)
	}
	return text
}
