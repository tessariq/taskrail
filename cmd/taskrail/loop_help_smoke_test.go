package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tessariq/taskrail/internal/taskrail"
)

// TestLoopHelpDescribesExecution guards against the help surface drifting back
// to describing the default invocation as a preview. `loop` launches real
// external child processes and, under `--parallel >1`, clones the repository and
// fast-forwards the attached branch; only `--dry-run` previews.
func TestLoopHelpDescribesExecution(t *testing.T) {
	out, err := runRoot(t, "loop", "--help")
	if err != nil {
		t.Fatalf("loop --help: %v (output %q)", err, out)
	}
	summary, _, found := strings.Cut(out, "\nUsage:")
	if !found {
		t.Fatalf("loop help has no usage section: %q", out)
	}
	// A regression is not "the word preview disappeared" but "a sentence claims
	// the default invocation previews". Bind the word to --dry-run per sentence,
	// so text like "the default invocation previews the run; see --dry-run"
	// still fails.
	for _, sentence := range strings.Split(summary, ". ") {
		if !strings.Contains(strings.ToLower(sentence), "preview") {
			continue
		}
		if !strings.Contains(sentence, "--dry-run") {
			t.Fatalf("help sentence claims previewing without naming --dry-run: %q", sentence)
		}
	}
	for _, want := range []string{
		"--dry-run",
		"external",
		"--check",
		"caller-owned read-only executable gate",
		"no arguments or shell",
	} {
		if !strings.Contains(summary, want) {
			t.Fatalf("loop help description missing %q: %q", want, summary)
		}
	}
	flags := out[strings.Index(out, "Flags:"):]
	for _, line := range strings.Split(flags, "\n") {
		if !strings.Contains(line, "--parallel") && !strings.Contains(line, "--max-iterations") {
			continue
		}
		if strings.Contains(strings.ToLower(line), "preview") {
			t.Fatalf("execution flag help describes previewing: %q", line)
		}
	}
	if !strings.Contains(flags, "--dry-run") {
		t.Fatalf("loop help lost the --dry-run flag: %q", flags)
	}
	usage := newLoopCmd().Flags().Lookup("check").Usage
	if !strings.Contains(usage, "required for effective parallel width >1") || strings.Contains(usage, "sequential only") {
		t.Fatalf("check flag help contradicts parallel requirement: %q", usage)
	}
}

// T-611: --review-protocol shipped while the packaged skill still said that
// checked review delivery needs a future protocol. A new flag must reach the skill.
func TestLoopSkillNamesEveryLoopFlag(t *testing.T) {
	skill, err := os.ReadFile(filepath.Join("..", "..", "internal", "taskrail", "skills", "taskrail-loop", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	help, err := runRoot(t, "loop", "--help")
	if err != nil {
		t.Fatal(err)
	}
	flags := regexp.MustCompile(`(?m)^ +(?:-[^h], )?(--[a-z0-9-]+)`).FindAllStringSubmatch(help, -1)
	if len(flags) == 0 {
		t.Fatalf("no flags found in loop help: %q", help)
	}
	for _, flag := range flags {
		if !strings.Contains(string(skill), flag[1]) {
			t.Errorf("taskrail-loop skill does not name %s", flag[1])
		}
	}
}

// T-626: users who read only the help or the skill missed limits that docs/loop.md states.
func TestLoopHelpAndSkillStateLimitsOfTheDocs(t *testing.T) {
	const label = "`--parallel` above one and `--delivery review` are experimental in v0.5."
	help, err := runRoot(t, "loop", "--help")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(help, strings.ReplaceAll(label, "`", "")) {
		t.Errorf("loop help lacks the experimental label: %q", help)
	}
	for flag, wants := range map[string][]string{
		"max-review-rounds": {"default implementation_review_max_rounds in .taskrail/config.yml"},
		"workspace-root":    {"default the temporary directory of the system", "always refused on Windows"},
	} {
		line := regexp.MustCompile(`(?m)^ +--` + flag + ` .*$`).FindString(help)
		for _, want := range wants {
			if !strings.Contains(line, want) {
				t.Errorf("help of --%s lacks %q: %q", flag, want, line)
			}
		}
	}

	data, err := os.ReadFile(filepath.Join("..", "..", "internal", "taskrail", "skills", "taskrail-loop", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	skill := strings.Join(strings.Fields(string(data)), " ")
	labelAt, askAt := strings.Index(skill, label), strings.Index(skill, "Ask only for choices")
	if labelAt < 0 || askAt < labelAt {
		t.Errorf("taskrail-loop skill must state the experimental label before it asks: label at %d, first question at %d", labelAt, askAt)
	}
}

func TestRenderLoopDryRunIncludesResolvedCheck(t *testing.T) {
	for _, selected := range []*taskrail.TaskLoopRow{nil, {TaskID: "T-001-ready"}} {
		report := taskrail.LoopDryRunResult{Action: "run", Reason: "ready", SelectedTask: selected}
		before := renderLoopDryRun(report)
		report.Check = &taskrail.LoopCheck{Path: "/caller/check", SHA256: strings.Repeat("a", 64)}
		after := renderLoopDryRun(report)
		if !strings.HasPrefix(after, before) || !strings.Contains(after, "check:/caller/check") || !strings.Contains(after, "sha256:"+strings.Repeat("a", 64)) {
			t.Fatalf("dry-run text lost resolved check: %q", after)
		}
	}
}
