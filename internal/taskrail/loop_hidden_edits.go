package taskrail

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// loopHiddenEdits fingerprints the tracked files that differ from the index although
// git status is silent about them, because skip-worktree or assume-unchanged is set.
// Users set these flags too, so only a difference between two looks says what a child
// did (T-609).
//
// Git compares the files with a temporary index that lists them without their flags.
// It thus applies its own rules for line endings, filters, modes, links, and
// submodules, and the index of the user stays as it is.
func loopHiddenEdits(root string) (map[string]string, error) {
	listed, err := gitCommand(root, "ls-files", "-z", "-v", "--stage")
	if err != nil {
		return nil, fmt.Errorf("list flags of tracked files: %w", err)
	}
	var present, missing, skipped []string
	var entries strings.Builder
	for line := range strings.SplitSeq(listed, "\x00") {
		tag, entry, _ := strings.Cut(line, " ")
		if tag != "S" && tag != "s" && tag != "h" {
			continue
		}
		_, name, _ := strings.Cut(entry, "\t")
		_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name)))
		switch {
		case !isAbsent(err):
			present = append(present, name)
			entries.WriteString(entry + "\x00")
		case tag == "h":
			missing = append(missing, name)
		default:
			skipped = append(skipped, name)
		}
	}
	if len(skipped) != 0 {
		sparse, err := gitCommand(root, "config", "--bool", "core.sparseCheckout")
		if err != nil && gitExitCode(err) != 1 { // 1 means unset
			return nil, fmt.Errorf("read core.sparseCheckout: %w", err)
		}
		if strings.TrimSpace(sparse) != "true" { // Git itself removes files from a sparse checkout.
			missing = append(missing, skipped...)
		}
	}
	differing := present
	if len(present) != 0 {
		names, err := differingFromEntries(root, entries.String())
		switch {
		case err == nil:
			differing = names
		case gitExitCode(err) <= 0:
			return nil, fmt.Errorf("compare flagged files: %w", err)
		}
		// Git fails if, for example, a required filter does. The flags kept it from
		// running so far, so it must not stop a loop now. Without this comparison, an
		// unedited file counts too, but the next look normally finds it the same.
	}
	hidden := make(map[string]string)
	for _, name := range slices.Concat(differing, missing) {
		hidden[name] = hiddenEditFingerprint(filepath.Join(root, filepath.FromSlash(name)))
	}
	return hidden, nil
}

// differingFromEntries takes and compares index entries in the format of
// git ls-files -z --stage.
func differingFromEntries(root, entries string) ([]string, error) {
	dir, err := os.MkdirTemp("", "taskrail-index-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	git := func(stdin string, args ...string) (string, error) {
		// The user's settings could write to the repository, start a daemon, flag the
		// entries again, list unedited files, or run a hook file. The directory has none.
		pinned := []string{"-C", root, "-c", "core.splitIndex=false", "-c", "core.fsmonitor=false", "-c", "core.ignoreStat=false",
			"-c", "diff.autoRefreshIndex=true", "-c", "core.hooksPath=" + dir}
		command := exec.Command("git", append(pinned, args...)...)
		command.Env = append(readOnlyGitEnvironment(), "GIT_INDEX_FILE="+filepath.Join(dir, "index"))
		command.Stdin = strings.NewReader(stdin)
		output, err := command.Output()
		return string(output), err
	}
	if _, err := git(entries, "update-index", "-z", "--index-info"); err != nil {
		return nil, err
	}
	// A build may write untracked files into a submodule. See also submoduleEdit.
	output, err := git("", "diff", "--name-only", "-z", "--no-renames", "--ignore-submodules=untracked")
	return strings.FieldsFunc(output, func(r rune) bool { return r == 0 }), err
}

// hiddenEditFingerprint has no error, because git status does not read a flagged file.
// One that cannot be read must not stop a loop, and its content counts as unchanged.
func hiddenEditFingerprint(file string) string {
	info, err := os.Lstat(file)
	if isAbsent(err) {
		return "missing"
	}
	if err != nil {
		return "unreadable"
	}
	var content string
	switch {
	case info.IsDir() && exists(filepath.Join(file, ".git")):
		content, err = submoduleEdit(file)
	case info.Mode()&os.ModeSymlink != 0:
		content, err = os.Readlink(file)
	case info.Mode().IsRegular():
		var data []byte
		data, err = os.ReadFile(file)
		content = string(data)
	}
	if err != nil {
		content = "unreadable"
	}
	// Git tracks no permission but this one.
	return fmt.Sprintf("%v %v %x", info.Mode().Type(), info.Mode()&0o100, sha256.Sum256([]byte(content)))
}

// submoduleEdit describes how a submodule differs from its own commit. Git diff would
// refresh the index there, which is the user's, and run a hook after that.
func submoduleEdit(root string) (string, error) {
	var edit string
	for _, args := range [][]string{{"rev-parse", "HEAD"}, {"-c", "diff.autoRefreshIndex=false", "-c", "core.fsmonitor=false", "diff", "--binary", "--no-renames", "--no-ext-diff", "--no-textconv", "HEAD"}} {
		output, err := worktreeGit(root, args...).Output()
		if err != nil {
			return "", err
		}
		edit += string(output)
	}
	return edit, nil
}

// changedHiddenEdits compares two looks around a child. It returns the files that hide
// another edit than before, and those whose earlier edit is gone. The earlier edit is
// the user's, and nothing else keeps it.
func changedHiddenEdits(root string, before, after map[string]string) (left, lost []string) {
	for name, fingerprint := range after {
		if previous, ok := before[name]; !ok || previous != fingerprint {
			left = append(left, name)
		}
	}
	for name, previous := range before {
		if _, ok := after[name]; ok {
			continue
		}
		// The child may only have cleared the flag or committed the edit. Git shows both.
		if hiddenEditFingerprint(filepath.Join(root, filepath.FromSlash(name))) != previous {
			lost = append(lost, name)
		}
	}
	slices.Sort(left)
	slices.Sort(lost)
	return left, lost
}

func hiddenEditViolations(root string, before, after map[string]string) []MachineViolation {
	var violations []MachineViolation
	report := func(message string, names []string) {
		if len(names) != 0 {
			violations = append(violations, loopDeliveryViolation("delivery_dirty", message+quoteSomeFiles(names)))
		}
	}
	left, lost := changedHiddenEdits(root, before, after)
	report("the child left edits of tracked files that no commit contains and that git status does not show, because skip-worktree or assume-unchanged is set: ", left)
	report("the child replaced local edits that were there before it and that skip-worktree or assume-unchanged hid from git status: ", lost)
	return violations
}
