package taskrail

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var crlf = []byte("\r\n")

func withLF(data []byte) []byte { return bytes.ReplaceAll(data, crlf, []byte("\n")) }

// convertedFiles holds the LF form of files that a refused command read with
// CRLF line endings. Published reviews are bound by exact bytes, and Git can
// convert them on checkout. The refusal stands. When the same check accepts the
// LF form, the message can name the cause and the way back (T-522).
type convertedFiles struct {
	lf map[string][]byte
	// spec also restores the selected spec. A review made in a converted checkout
	// binds the CRLF spec, so callers try the reviews with and without it.
	spec bool
}

// restore returns the LF form of data and records the file. A nil receiver reads
// the file as it is.
func (c *convertedFiles) restore(logical string, data []byte) []byte {
	if c == nil || !bytes.Contains(data, crlf) {
		return data
	}
	if c.lf == nil {
		c.lf = map[string][]byte{}
	}
	c.lf[logical] = withLF(data)
	return c.lf[logical]
}

func (c *convertedFiles) restoreSpec(logical string, data []byte) []byte {
	if c == nil || !c.spec {
		return data
	}
	return c.restore(logical, data)
}

func (c *convertedFiles) restoreDirectory(directory string, files map[string][]byte) map[string][]byte {
	restored := make(map[string][]byte, len(files))
	for name, data := range files {
		restored[name] = c.restore(path.Join(directory, name), data)
	}
	return restored
}

// explainConvertedReview adds the cause and the fix to a refusal that the LF form
// of the files resolves. The last commit has to hold the same text, because the
// steps restore the files from it. Checkouts do not touch local storage, and
// without Git nothing here applies.
func (s *Service) explainConvertedReview(refusal error, c *convertedFiles, next string) error {
	if s.paths.Storage.Mode == StorageLocal || s.paths.WorktreeRoot == "" || len(c.lf) == 0 {
		return refusal
	}
	files := slices.Sorted(maps.Keys(c.lf))
	var committedCRLF []string
	for _, file := range files {
		committed, err := readGitTreeBlob(s.paths.RepoRoot, "HEAD", file)
		if err != nil || !bytes.Equal(withLF(committed), c.lf[file]) {
			return refusal
		}
		if !bytes.Equal(committed, c.lf[file]) {
			committedCRLF = append(committedCRLF, file)
		}
	}
	steps, ok := s.convertedReviewSteps(files, committedCRLF)
	if !ok {
		return refusal
	}
	named := strconv.Quote(files[0])
	if len(files) > 1 {
		named = fmt.Sprintf("%s and %d more", named, len(files)-1)
	}
	return fmt.Errorf("%w\nOnly the line endings differ: %s changed from LF to CRLF. To restore the exact files, run in the repository root:\n%s\n%s", refusal, named, steps, next)
}

// convertedReviewSteps removes the files with git rm before the rule exists. With
// the rule, Git can report every converted file as modified, and git rm is the
// step that refuses to touch real changes. A checkout cannot restore a file that
// the commit itself holds with CRLF, so the user saves that one. It returns no
// steps for a directory name that a terminal cannot show safely.
func (s *Service) convertedReviewSteps(files, committedCRLF []string) (string, bool) {
	var rules, arguments []string
	for _, directory := range []string{path.Join(s.paths.LogicalPlanningDir, "reviews"), s.paths.LogicalSpecsDir} {
		if !slices.ContainsFunc(files, func(file string) bool { return pathContains(directory, file) }) {
			continue
		}
		if strings.ContainsFunc(directory, func(char rune) bool { return !strconv.IsPrint(char) }) {
			return "", false
		}
		rules = append(rules, "       "+exactBytesRule(directory))
		arguments = append(arguments, gitPathArgument(directory))
	}
	directories := strings.Join(arguments, " ")
	steps := fmt.Sprintf(`  1. git rm -r -q -- %s
     If this reports local changes, stop and see below: step 4 discards them.
  2. Add as new lines at the end of .gitattributes:
%s
  3. git add .gitattributes
  4. git checkout HEAD -- %s
`, directories, strings.Join(rules, "\n"), directories)
	skip := "2, 3, and 5"
	if len(committedCRLF) == 0 {
		steps += "  5. git commit -m \"Keep exact line endings\" -- .gitattributes\n"
	} else {
		skip = "2 and 3"
		var names, paths []string
		for _, file := range committedCRLF {
			names = append(names, strconv.Quote(file))
			paths = append(paths, gitPathArgument(file))
		}
		steps += fmt.Sprintf(`  5. Save with LF line endings, without another change, because the last commit holds CRLF: %s
  6. git commit -m "Keep exact line endings" -- .gitattributes %s
`, strings.Join(names, ", "), strings.Join(paths, " "))
	}
	return steps + fmt.Sprintf(`If the last commit already has the lines of step 2, skip steps %s.
If step 1 reports local changes, do not commit them: run git stash push -- %s and start again. After the last step, git stash show --numstat --ignore-cr-at-eol lists the files that you changed. Get each one back with git restore --source=stash -- <file>, and save it with LF line endings.`, skip, directories), true
}

// exactBytesRule is the .gitattributes line that keeps Git from converting the
// files below a directory. Git reads a pattern with a space only in quotes.
func exactBytesRule(directory string) string {
	pattern := strings.NewReplacer("*", `\*`, "?", `\?`, "[", `\[`).Replace(directory) + "/**"
	if strings.HasPrefix(pattern, "#") || strings.HasPrefix(pattern, "!") {
		pattern = `\` + pattern
	}
	if strings.ContainsAny(pattern, ` "`) {
		pattern = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(pattern) + `"`
	}
	return pattern + " -text"
}

var plainShellWord = regexp.MustCompile(`^[a-zA-Z0-9/._-]+$`)

// gitPathArgument writes a file or directory as one literal pathspec that a
// shell passes on unchanged.
func gitPathArgument(logical string) string {
	if strings.ContainsAny(logical, "*?[") || strings.HasPrefix(logical, ":") {
		logical = ":(literal)" + logical
	}
	switch {
	case plainShellWord.MatchString(logical):
		return logical
	case !strings.ContainsAny(logical, "$`\"!"):
		return `"` + logical + `"`
	default:
		return "'" + strings.ReplaceAll(logical, "'", `'\''`) + "'"
	}
}

// explainConvertedMemory accepts the LF form only in its canonical encoding.
func (s *Service) explainConvertedMemory(logical string, data []byte, refusal error) error {
	converted := &convertedFiles{}
	if _, err := DecodeWorkflowIndex(converted.restore(logical, data)); err != nil {
		return refusal
	}
	return s.explainConvertedReview(refusal, converted,
		"Then start the workflow review again, because a report binds the old commit and memory.")
}

// explainConvertedImport repeats the checks of a refused reviewed import on the
// LF form. The operand may name the digest of either form, because review show
// reports the converted one.
func (s *Service) explainConvertedImport(input ReviewedImportInput, refusal error) error {
	directory := path.Dir(input.ReviewManifestPath)
	read, _, readErr := s.readReviewDirectory(directory, "published decomposition")
	state, tasks, stateErr := s.loadStateAndTasks()
	if errors.Join(readErr, stateErr) != nil {
		return refusal
	}
	for _, spec := range []bool{false, true} {
		converted := &convertedFiles{spec: spec}
		files := converted.restoreDirectory(directory, read)
		for name, digest := range map[string]string{"draft.json": input.ExpectSHA256, "manifest.json": input.ExpectReviewSHA256} {
			if digest != digestRaw(files[name]) && digest != digestRaw(read[name]) {
				return refusal
			}
		}
		if _, err := s.decodePublishedDecomposition(input, files, state, tasks, converted); err == nil {
			return s.explainConvertedReview(refusal, converted,
				"Then run the command again. If you read a digest from a converted file, read it again.")
		}
	}
	return refusal
}

// explainConvertedSpecReview explains a refused decomposition publication. A
// proposal made in the converted checkout binds the converted bytes and has to be
// made again, so the published review and its spec are also checked alone.
func (s *Service) explainConvertedSpecReview(files map[string][]byte, subjects DecompositionSubjects, refusal error) error {
	const next = "Then run the command again. If the proposal binds a converted file, create the proposal again."
	published := validatePostSpecReview(subjects)
	for _, spec := range []bool{false, true} {
		converted, restored := &convertedFiles{spec: spec}, subjects
		restored.SpecReviewFiles = converted.restoreDirectory(path.Dir(subjects.SpecReviewManifestPath), subjects.SpecReviewFiles)
		restored.Spec = converted.restoreSpec(subjects.SpecPath, subjects.Spec)
		if _, err := DecodeDecompositionBundle(files, restored); err == nil {
			return s.explainConvertedReview(refusal, converted, next)
		}
		if published != nil && validatePostSpecReview(restored) == nil {
			return s.explainConvertedReview(WithMachineErrorCode(MachineCodeInvalidProposal, published), converted, next)
		}
	}
	return refusal
}
