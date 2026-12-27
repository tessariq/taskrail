package taskrail

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// The committed-mode artifact ignore is one marked block in the worktree-root
// .gitignore. Committed bytes are the only ignore state that travels with a
// clone, which is what the gitignored-artifacts contract requires
// (specs/v0.2.0.md "Portable Committed State"); local mode keeps its own
// marked block in .git/info/exclude instead.
const (
	artifactsIgnoreBegin = "# taskrail artifacts begin"
	artifactsIgnoreEnd   = "# taskrail artifacts end"
	gitignoreFile        = ".gitignore"
)

// artifactIgnorePlan is the decision of init, retrofit, and local promotion for the
// worktree-root .gitignore: the reported write-entry action, the candidate bytes
// when the command appends, and whether the transaction can digest the file at all.
type artifactIgnorePlan struct {
	action    string
	original  []byte
	candidate []byte
	// bindable reports whether the transaction may bind the file: an
	// absent or regular .gitignore can be digest-bound, while a linked or
	// special file cannot and only a no-write preserve may proceed unbound.
	bindable bool
}

// planArtifactIgnore decides how a command whose result is committed storage treats
// the worktree-root .gitignore. Only committed storage manages it — local mode
// keeps the worktree clean through its own .git/info/exclude block — and
// outside a Git worktree there is no ignore state at all, so both report no
// entry and write nothing. A .gitignore that already addresses the artifacts
// directory — through Taskrail's own block, an equivalent user rule, or a
// deliberate negation — is preserved byte-for-byte; otherwise the command
// appends the marked block without touching unrelated user lines.
func (s *Service) planArtifactIgnore() (artifactIgnorePlan, error) {
	if s.paths.WorktreeRoot == "" || s.paths.Storage.Mode != StorageCommitted {
		return artifactIgnorePlan{}, nil
	}
	entry := s.artifactsIgnoreEntry()
	physical := filepath.Join(s.paths.WorktreeRoot, gitignoreFile)
	original, err := readGitignore(physical)
	if err != nil {
		return artifactIgnorePlan{}, err
	}
	bindable := absentOrRegularFile(physical)
	if gitignoreManagesArtifacts(string(original), entry) {
		return artifactIgnorePlan{action: writeActionPreserve, original: original, bindable: bindable}, nil
	}
	// A non-regular .gitignore (a symlink, as in stow/dotfiles setups) is read
	// through for the decision above but never written through: appending
	// would modify its target, so the command refuses and names the rule to add.
	if !bindable {
		return artifactIgnorePlan{}, WithMachineErrorCode(MachineCodePathBlocked,
			fmt.Errorf("%s is not a regular file: add the line %s to it by hand and run the command again", gitignoreFile, entry))
	}
	action := writeActionRefresh
	if original == nil {
		action = writeActionCreate
	}
	return artifactIgnorePlan{
		action:    action,
		original:  original,
		candidate: appendArtifactsIgnore(original, entry),
		bindable:  true,
	}, nil
}

// artifactsIgnoreEntry is the anchored .gitignore line for the configured
// artifacts directory, derived from the logical planning directory so a
// relocated planning tree is ignored at its real location. The line is a
// pattern, so the characters Git gives a meaning are escaped.
func (s *Service) artifactsIgnoreEntry() string {
	literal := strings.NewReplacer("*", `\*`, "?", `\?`, "[", `\[`).Replace(s.paths.LogicalPlanningDir)
	return "/" + path.Join(literal, "artifacts") + "/"
}

// readGitignore reads the worktree-root .gitignore for the ignore decision.
// Reading follows a symlink so an already-managed linked file still reports
// preserve; the write decision in planArtifactIgnore refuses before any
// non-regular file is rewritten. An absent file is no error.
func readGitignore(physical string) ([]byte, error) {
	data, err := os.ReadFile(physical)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("read %s: %w", gitignoreFile, err))
	}
	return data, nil
}

func absentOrRegularFile(path string) bool {
	info, err := os.Lstat(path)
	return errors.Is(err, os.ErrNotExist) || err == nil && info.Mode().IsRegular()
}

// gitignoreManagesArtifacts reports whether existing .gitignore content
// already addresses the artifacts directory: an exact rule that ignores it, an
// exact negation that deliberately re-includes it, or a line for it in Taskrail's
// own block, which the user may have narrowed or commented out. In each of those
// shapes nothing is appended — the last matching pattern wins in .gitignore, so
// a later append could only override an explicit user choice. The block markers
// alone prove nothing: a block written for another planning directory does not
// ignore this one. Rules are read as Git reads them: without a byte order mark,
// the CR of a CRLF ending, and trailing spaces, but with tabs and leading
// whitespace. A line in the block only has to start with the directory (T-509).
func gitignoreManagesArtifacts(text, entry string) bool {
	equivalent := strings.Trim(entry, "/")
	inBlock := false
	for _, raw := range strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n") {
		line := strings.TrimRight(strings.TrimSuffix(raw, "\r"), " ")
		switch line {
		case artifactsIgnoreBegin:
			inBlock = true
		case artifactsIgnoreEnd:
			inBlock = false
		}
		if strings.Trim(strings.TrimPrefix(line, "!"), "/") == equivalent ||
			inBlock && strings.HasPrefix(strings.TrimLeft(line, "# !/")+"/", equivalent+"/") {
			return true
		}
	}
	return false
}

// appendArtifactsIgnore appends the marked block after the existing bytes,
// inserting a separating newline only when user content lacks one so the last
// user line is never merged into the block and no user byte is dropped. A CRLF
// file gains CRLF lines: with core.autocrlf and core.safecrlf set to true, Git
// refuses to add a file with mixed endings.
func appendArtifactsIgnore(original []byte, entry string) []byte {
	text, eol := string(original), "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += eol
	}
	return []byte(text + artifactsIgnoreBegin + eol + entry + eol + artifactsIgnoreEnd + eol)
}

// refuseIgnoredMarker stops a committed init, retrofit, or upgrade while Git ignores the
// marker: git add -A would skip it, and only a clone would show that the commit is broken
// (T-534). A tracked marker passes, because Git keeps it whatever the rules say. So does
// one that Git gives no answer about, as init also works where Git cannot run.
func (s *Service) refuseIgnoredMarker() error {
	problem, source := s.markerIgnoreRule()
	if problem == "" {
		return nil
	}
	step := "remove or narrow that rule, then try again"
	marker, _, markerErr := readMarker(s.paths.RepoRoot)
	switch {
	case markerErr == nil && marker.StorageMode == StorageLocal:
		step = "a local plan was started here in the meantime, so check it with taskrail status"
	case exists(markerPath(s.paths.RepoRoot)):
		step = s.forceAddMarker() + ", then try again"
	case strings.HasSuffix(source, "info/exclude"):
		// All worktrees share this file, and the rule can hide the plan of another one, or the
		// skills of a deleted plan.
		step = fmt.Sprintf("if no worktree of this repository has ignored files of a local plan in .taskrail, .agents/skills, or .claude/skills, remove that rule, or the whole block from %q to %q if it is in one, then try again; otherwise use a separate clone for a committed plan, because those files need the rule",
			localExcludeBegin, localExcludeEnd)
	}
	return WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("%s; %s", problem, step))
}

// withIgnoredMarker adds to a verdict that Git ignores the marker of a committed plan, as
// after a commit was redone beside a local plan in another worktree. A loop refuses because
// of it, since it needs a valid plan. Writers, promotions, and recoveries only report it:
// they worked in this state before, and the old exclude rules can hide the marker while a
// promotion validates its result (T-558).
func (s *Service) withIgnoredMarker(result ValidationResult) ValidationResult {
	if !exists(markerPath(s.paths.RepoRoot)) {
		return result // an older layout can have none
	}
	problem, _ := s.markerIgnoreRule()
	if problem == "" {
		return result
	}
	violation := newViolation(MachineCodeRepositoryInvalid, markerRelPath(), "%s; %s, and commit it", problem, s.forceAddMarker())
	return ValidationResult{Violations: append(slices.Clone(result.Violations), violation)}
}

func (s *Service) forceAddMarker() string {
	return fmt.Sprintf("run git add -f %s in %s", markerRelPath(), s.paths.WorktreeRoot)
}

// markerIgnoreRule says why Git ignores the untracked marker of a committed plan, and
// returns the file of the rule as Git names it. Both are empty if Git does not say so.
func (s *Service) markerIgnoreRule() (problem, source string) {
	if s.paths.WorktreeRoot == "" || s.paths.Storage.Mode != StorageCommitted {
		return "", ""
	}
	command := worktreeGit(s.paths.WorktreeRoot, "check-ignore", "--verbose", "--stdin", "-z")
	command.Stdin = strings.NewReader(markerRelPath() + "\x00")
	output, err := command.Output()
	fields := strings.Split(string(output), "\x00") // source, line, rule, path, and an empty end
	if err != nil || len(fields) != 5 {
		return "", ""
	}
	source, line, rule := fields[0], fields[1], fields[2]
	if strings.HasPrefix(rule, "!") {
		return "", "" // Git also reports a rule that keeps the marker visible
	}
	file := filepath.FromSlash(source)
	if !filepath.IsAbs(file) {
		file = filepath.Join(s.paths.WorktreeRoot, file)
	}
	return fmt.Sprintf("Git ignores %s because of the rule %s in line %s of %s, so a commit would lack it", markerRelPath(), rule, line, file), source
}
