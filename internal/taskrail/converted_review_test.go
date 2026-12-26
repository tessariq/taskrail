package taskrail

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// convertedReviewFixture commits one decomposition session, the review and spec
// it binds, and a workflow memory, all over several lines. It returns the operands
// that import the session and those that publish the same bytes from a proposal.
func convertedReviewFixture(t *testing.T) (*Service, func(...string) string, ReviewedImportInput, ReviewPublishInput) {
	t.Helper()
	repo, git := workflowEvidenceGitRepo(t)
	seedFixtureTree(t, repo)
	markCurrentLayout(t, repo)
	git("config", "core.autocrlf", "false")
	writeFile(t, filepath.Join(repo, ".gitignore"), "planning/artifacts/\n")
	svc, err := NewService(repo)
	if err != nil {
		t.Fatal(err)
	}
	seedPublishedDecomposition(t, svc)

	indent := func(data []byte) []byte {
		var out bytes.Buffer
		if err := json.Indent(&out, data, "", "  "); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	files, subjects := decompositionGolden()
	review := subjects.SpecReviewFiles
	for _, lens := range specReviewLensOrder {
		name := specReview2LensPath(2, lens)
		review[name] = indent(review[name])
		refreshRoundLensDigest(review, name)
	}
	review["manifest.json"] = indent(review["manifest.json"])
	files["review-1.json"] = replacePromptBindingDigest(t, files["review-1.json"], "task-decomposition-adversarial")
	files["draft.json"], files["trace.json"] = indent(files["draft.json"]), indent(files["trace.json"])
	replaceManifestDigest(files, "spec_review_manifest_sha256", digestRaw(review["manifest.json"]), 1)
	refreshDecompositionFinalDigests(files)
	files["manifest.json"] = indent(files["manifest.json"])

	session, proposal := "planning/reviews/decomposition/v0.5.0/decomposition-1", "planning/artifacts/review-proposals/decomposition/decomposition-1"
	for name, data := range files {
		writeFile(t, filepath.Join(repo, filepath.FromSlash(session), name), string(data))
		writeFile(t, filepath.Join(repo, filepath.FromSlash(proposal), name), string(data))
	}
	for name, data := range review {
		writeFile(t, filepath.Join(repo, filepath.Dir(filepath.FromSlash(subjects.SpecReviewManifestPath)), name), string(data))
	}
	writeFile(t, filepath.Join(repo, filepath.FromSlash(workflowMemoryPath)), string(mustEncodeIndex(t, emptyWorkflowIndex())))
	git("add", ".")
	git("commit", "-q", "-m", "published reviews")
	return svc, git, ReviewedImportInput{
			DraftPath: session + "/draft.json", ExpectSHA256: digestRaw(files["draft.json"]),
			ReviewManifestPath: session + "/manifest.json", ExpectReviewSHA256: digestRaw(files["manifest.json"]),
		}, ReviewPublishInput{
			Type: "decomposition", Proposal: proposal, Destination: session, Spec: "v0.5.0", ExpectSpecSHA256: digestRaw(subjects.Spec),
			SpecReview: subjects.SpecReviewManifestPath, ExpectSpecReviewSHA256: digestRaw(review["manifest.json"]), DryRun: true,
		}
}

// checkoutAgain writes the files of a commit again with one conversion setting,
// as a branch switch does.
func checkoutAgain(git func(...string) string, commit, autocrlf string) {
	git("config", "core.autocrlf", autocrlf)
	git("reset", "-q", "--hard", commit)
	git("rm", "-r", "-q", "--", "planning/reviews", "specs")
	git("checkout", "-q", "HEAD", "--", "planning/reviews", "specs")
}

// followPrintedSteps runs the numbered steps of a refusal as they are printed.
func followPrintedSteps(t *testing.T, repo string, git func(...string) string, refusal error) {
	t.Helper()
	for _, line := range strings.Split(refusal.Error(), "\n") {
		if rule, found := strings.CutPrefix(line, "       "); found {
			attributes := filepath.Join(repo, ".gitattributes")
			old, _ := os.ReadFile(attributes)
			writeFile(t, attributes, string(old)+rule+"\n")
		}
		if _, files, found := strings.Cut(line, "because the last commit holds CRLF: "); found {
			saved := filepath.Join(repo, filepath.FromSlash(strings.Trim(files, `"`)))
			writeFile(t, saved, strings.ReplaceAll(readFileString(t, saved), "\r\n", "\n"))
		}
		if step := regexp.MustCompile(`^  \d\. git (.*)$`).FindStringSubmatch(line); step != nil {
			words := csv.NewReader(strings.NewReader(step[1]))
			words.Comma = ' '
			args, err := words.Read()
			if err != nil {
				t.Fatal(err)
			}
			git(args...)
		}
	}
}

func TestConvertedReviewRefusalPrintsStepsThatRestoreIt(t *testing.T) {
	svc, git, input, publication := convertedReviewFixture(t)
	repo := svc.paths.RepoRoot
	base := strings.TrimSpace(git("rev-parse", "HEAD"))
	readMemory := func() error { _, err := svc.workflowMemory(workflowMemoryPath); return err }
	importWith := func(input ReviewedImportInput) error {
		_, err := svc.PreviewReviewedImport(input)
		return err
	}
	for _, test := range []struct {
		name, file, code        string
		specRule, committedCRLF bool
		run                     func() error
	}{
		{"workflow memory", workflowMemoryPath, MachineCodeInvalidProposal, false, false, readMemory},
		{"workflow memory committed with CRLF", workflowMemoryPath, MachineCodeInvalidProposal, false, true, readMemory},
		{"import by published digests", input.DraftPath, MachineCodeSourceChanged, true, false, func() error { return importWith(input) }},
		{"import by digests of this checkout", input.DraftPath, MachineCodeInvalidProposal, true, false, func() error {
			current := input
			current.ExpectSHA256 = digestRaw([]byte(readFileString(t, filepath.Join(repo, filepath.FromSlash(input.DraftPath)))))
			current.ExpectReviewSHA256 = digestRaw([]byte(readFileString(t, filepath.Join(repo, filepath.FromSlash(input.ReviewManifestPath)))))
			return importWith(current)
		}},
		{"decomposition publication", path.Dir(publication.SpecReview) + "/", MachineCodeInvalidProposal, true, false, func() error {
			// The fixture already holds the session, so this refusal follows an accepted bundle.
			_, err := svc.ReviewPublish(publication)
			if MachineFailureFor(err).Code == MachineCodeDestinationExists {
				return nil
			}
			return err
		}},
	} {
		checkoutAgain(git, base, "false")
		if err := test.run(); err != nil {
			t.Fatalf("%s before the conversion: %v", test.name, err)
		}
		checkoutAgain(git, base, "true")
		if test.committedCRLF {
			git("config", "core.autocrlf", "false")
			git("add", "--renormalize", workflowMemoryPath)
			git("commit", "-q", "-m", "converted")
			checkoutAgain(git, "HEAD", "true")
		}
		if status := git("status", "--porcelain"); status != "" {
			t.Fatalf("status after the conversion = %q, want clean", status)
		}
		refusal := test.run()
		if refusal == nil || MachineFailureFor(refusal).Code != test.code || !strings.Contains(refusal.Error(), test.file) ||
			!strings.Contains(refusal.Error(), "\n       planning/reviews/** -text\n") ||
			strings.Contains(refusal.Error(), "\n       specs/** -text\n") != test.specRule {
			t.Fatalf("%s = %v (%s)", test.name, refusal, MachineFailureFor(refusal).Code)
		}
		followPrintedSteps(t, repo, git, refusal)
		if err := test.run(); err != nil {
			t.Fatalf("%s after the steps: %v", test.name, err)
		}
		if changed := git("status", "--porcelain") + git("diff", "--name-only", base); changed != ".gitattributes\n" {
			t.Fatalf("%s: the steps changed %q, want only .gitattributes", test.name, changed)
		}
	}
}

func TestConvertedReviewAdviceNeedsTheExactPublishedText(t *testing.T) {
	svc, git, input, publication := convertedReviewFixture(t)
	repo := svc.paths.RepoRoot
	base := strings.TrimSpace(git("rev-parse", "HEAD"))
	memory := filepath.Join(repo, filepath.FromSlash(workflowMemoryPath))
	draft := filepath.Join(repo, filepath.FromSlash(input.DraftPath))
	replaceIn := func(file, old, new string) {
		data := readFileString(t, file)
		if !strings.Contains(data, old) {
			t.Fatalf("%s holds no %q", file, old)
		}
		writeFile(t, file, strings.Replace(data, old, new, 1))
	}
	readMemory := func() error { _, err := svc.workflowMemory(workflowMemoryPath); return err }
	preview := func() error { _, err := svc.PreviewReviewedImport(input); return err }
	publish := func() error { _, err := svc.ReviewPublish(publication); return err }
	for _, test := range []struct {
		name   string
		change func()
		run    func() error
		advice bool
	}{
		// The edited memory is canonical with LF, so only the commit shows the edit.
		{"edited memory", func() { replaceIn(memory, `"next_finding_number": 1`, `"next_finding_number": 2`) }, readMemory, false},
		{"truncated memory in the commit", func() {
			replaceIn(memory, "}\r\n", "")
			git("commit", "-q", "-a", "-m", "truncated")
		}, readMemory, false},
		{"edited draft", func() { replaceIn(draft, "First task", "Other task") }, preview, false},
		{"converted memory", func() {}, readMemory, true},
		{"converted manifest alone", func() {
			manifest := filepath.Join(repo, filepath.FromSlash(publication.SpecReview))
			converted := readFileString(t, manifest)
			checkoutAgain(git, base, "false")
			writeFile(t, manifest, converted)
		}, publish, true},
		// A proposal made in this checkout binds the converted spec.
		{"converted proposal", func() {
			spec := digestRaw([]byte(readFileString(t, filepath.Join(repo, "specs", "v0.5.0.md"))))
			replaceIn(filepath.Join(repo, filepath.FromSlash(publication.Proposal), "trace.json"), publication.ExpectSpecSHA256, spec)
			publication.ExpectSpecSHA256 = spec
		}, publish, true},
		{"local storage", func() {
			local := *svc
			local.paths.Storage.Mode = StorageLocal
			svc = &local
		}, readMemory, false},
	} {
		checkoutAgain(git, base, "true")
		test.change()
		refusal := test.run()
		if refusal == nil {
			t.Fatalf("%s was accepted", test.name)
		}
		if strings.Contains(refusal.Error(), "line endings") != test.advice {
			t.Errorf("%s = %v, want advice %v", test.name, refusal, test.advice)
		}
	}
}

// A review made in a converted checkout binds the CRLF spec, so the steps must
// leave that spec alone.
func TestConvertedReviewAdviceKeepsAReviewedCRLFSpec(t *testing.T) {
	svc, git, _, publication := convertedReviewFixture(t)
	converted := digestRaw(bytes.ReplaceAll([]byte(readFileString(t, filepath.Join(svc.paths.SpecsDir, "v0.5.0.md"))), []byte("\n"), []byte("\r\n")))
	directory := path.Dir(publication.SpecReview)
	review, _, err := svc.readReviewDirectory(directory, "review")
	if err != nil {
		t.Fatal(err)
	}
	manifest := string(review["manifest.json"])
	for name, data := range review {
		review[name] = bytes.ReplaceAll(data, []byte(publication.ExpectSpecSHA256), []byte(converted))
		manifest = strings.ReplaceAll(manifest, digestRaw(data), digestRaw(review[name]))
	}
	review["manifest.json"] = []byte(strings.ReplaceAll(manifest, publication.ExpectSpecSHA256, converted))
	for name, data := range review {
		writeFile(t, filepath.Join(svc.paths.RepoRoot, filepath.FromSlash(directory), name), string(data))
	}
	git("commit", "-q", "-a", "-m", "review of a converted spec")
	checkoutAgain(git, "HEAD", "true")
	_, err = svc.ReviewPublish(publication)
	if err == nil || !strings.Contains(err.Error(), "git checkout HEAD -- planning/reviews\n") {
		t.Fatalf("publication = %v, want steps for the reviews alone", err)
	}
}

func TestExactBytesRuleMatchesOnlyItsDirectory(t *testing.T) {
	repo, git := workflowEvidenceGitRepo(t)
	for _, test := range []struct{ directory, other, rule, argument string }{
		{"planning/reviews", "other/planning/reviews", `planning/reviews/** -text`, `planning/reviews`},
		{"my plan/reviews", "my/reviews", `"my plan/reviews/**" -text`, `"my plan/reviews"`},
		{"p*[a]?/reviews", "pxaz/reviews", `p\*\[a]\?/reviews/** -text`, `":(literal)p*[a]?/reviews"`},
		{`a "*" b/reviews`, `a "x" b/reviews`, `"a \"\\*\" b/reviews/**" -text`, `':(literal)a "*" b/reviews'`},
		{"#plan/reviews", "plan/reviews", `\#plan/reviews/** -text`, `"#plan/reviews"`},
		{"!plan$x/reviews", "plan/reviews", `\!plan$x/reviews/** -text`, `'!plan$x/reviews'`},
	} {
		if got := exactBytesRule(test.directory); got != test.rule {
			t.Errorf("rule for %q = %s, want %s", test.directory, got, test.rule)
		}
		if got := gitPathArgument(test.directory); got != test.argument {
			t.Errorf("argument for %q = %s, want %s", test.directory, got, test.argument)
		}
		writeFile(t, filepath.Join(repo, ".gitattributes"), test.rule+"\n")
		inside, outside := test.directory+"/task/T-1/review.json", test.other+"/task/T-1/review.json"
		if got := strings.Split(git("check-attr", "-z", "text", "--", inside, outside), "\x00"); len(got) < 6 || got[2] != "unset" || got[5] != "unspecified" {
			t.Errorf("Git reads the rule for %q as %q", test.directory, got)
		}
	}
}
