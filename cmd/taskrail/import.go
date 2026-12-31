package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/tessariq/taskrail/internal/taskrail"
)

func newImportCmd() *cobra.Command {
	var (
		to         string
		emitPrompt bool
		apply      string
		reviewed   taskrail.ReviewedImportInput
	)

	cmd := &cobra.Command{
		Use:   "import [source]",
		Short: "Import markdown into task/spec/planning drafts, agent-assisted or structural (no LLM)",
		Long: "Turn a markdown source into Taskrail structure without any built-in LLM call.\n\n" +
			"Modes:\n" +
			"  import <src> --to <target>                structural preview: prints a draft as JSON\n" +
			"  import <src> --to <target> --emit-prompt  prints a ready-to-paste agent prompt\n" +
			"  import --apply <draft.json>               writes real spec/task files from a draft\n\n" +
			"A published reviewed decomposition uses its logical draft.json path plus " +
			"--expect-sha256, --review-manifest, and --expect-review-sha256: with --apply " +
			"to create the tasks, or as the source to preview them without writing.\n\n" +
			"The binary never calls a model: with --emit-prompt, your own agent writes the " +
			"draft. Every task needs a spec_ref before --apply, and the structural preview " +
			"leaves it out. Run taskrail validate after --apply, because a new version of a " +
			"spec can lack a heading that an existing task refers to. The source file is " +
			"never modified.",
		Args: machineArgs(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			isReviewed, err := reviewedImportFlags(cmd)
			if err == nil {
				err = validateImportArgs(args, to, emitPrompt, apply, isReviewed)
			}
			if err != nil {
				return publishMachineError(cmd, err, nil)
			}
			return runCommand(cmd, func(svc *taskrail.Service) (commandResult, error) {
				applyPath := strings.TrimSpace(apply)
				if isReviewed {
					if applyPath != "" {
						// Untrimmed, so apply refuses the same paths as the preview.
						reviewed.DraftPath = apply
						return reviewedImportResult(svc.ApplyReviewedImport(reviewed))
					}
					reviewed.DraftPath = args[0]
					return reviewedImportResult(svc.PreviewReviewedImport(reviewed))
				}
				if applyPath != "" {
					return applyDraftResult(svc, taskrail.ApplyDraftInput{DraftPath: applyPath})
				}
				if emitPrompt {
					return emitPromptResult(svc, args[0], to)
				}
				result, err := svc.Import(taskrail.ImportInput{SourcePath: args[0], Target: to})
				if err != nil {
					return commandResult{}, err
				}
				// Text mode prints the draft alone: it is the reviewable artifact a
				// caller redirects to a file and later feeds to --apply.
				draft, err := json.MarshalIndent(result.Draft, "", "  ")
				if err != nil {
					return commandResult{}, fmt.Errorf("marshal draft: %w", err)
				}
				return commandResult{shape: "ImportPreviewResult", value: result, text: string(draft)}, nil
			})
		},
	}

	cmd.Flags().StringVar(&to, "to", "", "import target: tasks, spec, or planning (preview and --emit-prompt)")
	cmd.Flags().BoolVar(&emitPrompt, "emit-prompt", false, "print an agent prompt instead of a structural draft")
	cmd.Flags().StringVar(&apply, "apply", "", "write real spec/task files from an agent-produced draft JSON file")
	cmd.Flags().StringVar(&reviewed.ExpectSHA256, "expect-sha256", "", "expected SHA-256 for a published ImportDraft v2")
	cmd.Flags().StringVar(&reviewed.ReviewManifestPath, "review-manifest", "", "published decomposition manifest for an ImportDraft v2")
	cmd.Flags().StringVar(&reviewed.ExpectReviewSHA256, "expect-review-sha256", "", "expected SHA-256 for a published decomposition manifest")
	addMachineJSONFlag(cmd)
	return cmd
}

// reviewedImportFlags reports whether the invocation names a published
// decomposition. The three operands bind one set of reviewed bytes, so a partial
// or empty set is refused instead of falling back to an unreviewed import.
func reviewedImportFlags(cmd *cobra.Command) (bool, error) {
	names := []string{"expect-sha256", "review-manifest", "expect-review-sha256"}
	given, usable := 0, 0
	for _, name := range names {
		flag := cmd.Flags().Lookup(name)
		if flag.Changed {
			given++
		}
		if strings.TrimSpace(flag.Value.String()) != "" {
			usable++
		}
	}
	if given == 0 {
		return false, nil
	}
	if usable != len(names) {
		return false, invalidArgumentsf("a reviewed import requires --expect-sha256, --review-manifest, and --expect-review-sha256 together")
	}
	return true, nil
}

// validateImportArgs rejects a mode combination import cannot honour, before any
// repository work.
func validateImportArgs(args []string, to string, emitPrompt bool, apply string, reviewed bool) error {
	if strings.TrimSpace(apply) != "" {
		if len(args) > 0 || to != "" || emitPrompt {
			return invalidArgumentsf("--apply ingests a draft file; do not combine it with a source, --to, or --emit-prompt")
		}
		return nil
	}
	if len(args) == 0 {
		return invalidArgumentsf("import requires a source file, or --apply <draft.json>")
	}
	if reviewed {
		if emitPrompt || (to != "" && to != string(taskrail.TargetTasks)) {
			return invalidArgumentsf("a reviewed import creates tasks from a published draft; do not combine it with --emit-prompt or another --to target")
		}
		return nil
	}
	if to == "" {
		return invalidArgumentsf("import requires --to (tasks, spec, or planning)")
	}
	return nil
}

// applyDraftResult writes a complete import transaction and reports only its
// committed spec and task files.
func applyDraftResult(svc *taskrail.Service, input taskrail.ApplyDraftInput) (commandResult, error) {
	result, err := svc.ApplyImportDraft(input)
	if err != nil {
		return commandResult{warnings: result.Warnings}, err
	}
	return commandResult{
		shape: "ImportV1ApplyResult", value: result,
		text:     strings.TrimSuffix(renderApplyArtifacts(result), "\n"),
		warnings: result.Warnings,
	}, nil
}

func reviewedImportResult(result taskrail.ReviewedImportResult, err error) (commandResult, error) {
	if err != nil {
		return commandResult{}, err
	}
	verb := "would create"
	if result.Applied {
		verb = "created"
	}
	var b strings.Builder
	for _, task := range result.Tasks {
		fmt.Fprintf(&b, "%s %s %s\n", verb, task.TaskID, task.Path)
	}
	b.WriteString(coverageSummaryLine(result.Coverage))
	return commandResult{shape: "ImportV2ApplyResult", value: result, text: b.String(), warnings: result.Warnings}, nil
}

// emitPromptResult renders the agent prompt shared by `import --emit-prompt` and
// `retrofit --emit-prompt`. Text mode prints the prompt itself, which is content
// for a human or another agent rather than a report about one.
func emitPromptResult(svc *taskrail.Service, source, target string) (commandResult, error) {
	result, err := svc.EmitImportPrompt(taskrail.EmitPromptInput{SourcePath: source, Target: target})
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{
		shape: "EmitPromptResult", value: result,
		text: strings.TrimSuffix(result.Prompt, "\n"),
	}, nil
}

// renderApplyArtifacts lists one line per artifact the import committed.
func renderApplyArtifacts(result taskrail.ApplyDraftResult) string {
	var b strings.Builder
	if result.SpecPath != "" {
		fmt.Fprintf(&b, "wrote spec %s\n", result.SpecPath)
	}
	for _, task := range result.Tasks {
		fmt.Fprintf(&b, "created %s %s\n", task.TaskID, task.Path)
	}
	return b.String()
}
