package taskrail

import (
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// loopIgnored says what Git ignored when a loop started. Users have ignore rules and
// ignored files of their own, so only a difference says what a child hid (T-615).
type loopIgnored struct {
	globalFile   string // the user's own, wherever the configuration places it
	globalRules  string
	excludeRules string            // of the exclude file of the repository
	files        map[string]string // untracked files; only a .gitignore has its content here
}

func loopIgnoredFiles(root string) (loopIgnored, error) {
	ignored := loopIgnored{files: make(map[string]string)}
	if err := ignored.readGlobal(root); err != nil {
		return loopIgnored{}, err
	}
	exclude, err := gitCommand(root, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return loopIgnored{}, fmt.Errorf("find the exclude file: %w", err)
	}
	listed, err := gitCommand(root, "ls-files", "-z", "--others")
	if err != nil {
		return loopIgnored{}, fmt.Errorf("list untracked files: %w", err)
	}
	ignored.excludeRules = readIgnoreRules(rootedPath(root, strings.TrimSuffix(exclude, "\n")))
	for _, name := range nulFields(listed) {
		ignored.files[name] = ""
		if path.Base(name) == ".gitignore" {
			ignored.files[name] = readIgnoreRules(rootedPath(root, name))
		}
	}
	return ignored, nil
}

// readGlobal reads the global ignore file that Git uses in root.
func (i *loopIgnored) readGlobal(root string) error {
	file, err := globalIgnoreFile(root)
	if err != nil {
		return fmt.Errorf("read core.excludesFile: %w", err)
	}
	i.globalFile, i.globalRules = file, readIgnoreRules(file)
	return nil
}

func globalIgnoreFile(root string) (string, error) {
	configured, err := gitCommand(root, "config", "--path", "--get", "core.excludesFile")
	if gitExitCode(err) != 1 { // 1 means unset
		return rootedPath(root, strings.TrimSuffix(configured, "\n")), err
	}
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "git", "ignore"), nil
	}
	if file := filepath.Join(os.Getenv("APPDATA"), "Git", "ignore"); runtime.GOOS == "windows" && exists(file) {
		return file, nil // since Git for Windows 2.46
	}
	// Git finds the home directory, also on Windows. It fails if there is none.
	file, _ := gitCommand(root, "-c", "core.excludesFile=~/.config/git/ignore", "config", "--path", "--get", "core.excludesFile")
	return rootedPath(root, strings.TrimSuffix(file, "\n")), nil
}

// rootedPath resolves a path that Git printed in root.
func rootedPath(root, name string) string {
	file := filepath.FromSlash(name)
	if filepath.IsAbs(file) {
		return file
	}
	return filepath.Join(root, file)
}

// readIgnoreRules has no error, because Git goes on without a file that it cannot read.
func readIgnoreRules(file string) string {
	data, _ := os.ReadFile(file)
	return strings.TrimPrefix(string(data), "\ufeff") // Git accepts it only at the start
}

// newlyHiddenFiles lists the files that are new since before and that Git ignores only
// because of a rule that is new too and that no commit contains.
//
// Tools such as pytest and virtualenv put a .gitignore with the rule * into a directory
// of their own. A .gitignore that hides itself therefore counts only if its directory
// has tracked files.
func newlyHiddenFiles(root, artifactsDir string, before loopIgnored) ([]string, error) {
	// Git applies the exclude file last.
	unruled, shown, err := untrackedUnderRules(root, before.globalRules+"\n"+before.excludeRules)
	if err != nil {
		return nil, fmt.Errorf("apply the earlier ignore rules: %w", err)
	}
	candidates := make(map[string]bool) // true if only a new rule outside a .gitignore can hide it
	for _, name := range unruled {
		candidates[name] = false
	}
	for _, name := range shown {
		candidates[name] = true
	}
	maps.DeleteFunc(candidates, func(name string, _ bool) bool {
		_, old := before.files[name]
		return old || strings.HasPrefix(name, artifactsDir+"/")
	})
	if len(candidates) == 0 {
		return nil, nil
	}
	matches, err := matchingIgnoreRules(root, slices.Collect(maps.Keys(candidates)))
	if err != nil {
		return nil, fmt.Errorf("find the ignore rules of new files: %w", err)
	}
	tracked, err := gitCommand(root, "ls-files", "-z")
	if err != nil {
		return nil, fmt.Errorf("list tracked files: %w", err)
	}
	holdsTracked := make(map[string]bool) // tracked files and the directories above them
	for _, name := range nulFields(tracked) {
		for ; !holdsTracked[name]; name = path.Dir(name) {
			holdsTracked[name] = true
		}
	}
	hidesItself := func(source string) bool {
		if path.Base(source) != ".gitignore" || !holdsTracked[path.Dir(source)] {
			return false
		}
		rules, old := before.files[source]
		return !old || rules != readIgnoreRules(rootedPath(root, source))
	}
	var hidden []string
	for name, source := range matches {
		// A tracked source is a committed .gitignore, or a tracked file that the
		// configuration names as the global one. Git names a rule for a directory before
		// the .gitignore in it, so the name counts too, unless an old .gitignore hides it.
		_, old := before.files[source]
		if !holdsTracked[source] && (candidates[name] || hidesItself(source) || !old && hidesItself(name)) {
			hidden = append(hidden, name)
		}
	}
	slices.Sort(hidden)
	return hidden, nil
}

// matchingIgnoreRules returns the file of the rule that hides each of names, if any.
func matchingIgnoreRules(root string, names []string) (map[string]string, error) {
	command := worktreeGit(root, "check-ignore", "--verbose", "--stdin", "-z")
	// The command refuses exported settings such as GIT_LITERAL_PATHSPECS, so the "./"
	// prefix below keeps Git from reading a leading colon as pathspec magic.
	command.Env = slices.DeleteFunc(command.Env, func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return strings.HasSuffix(name, "_PATHSPECS")
	})
	command.Stdin = strings.NewReader("./" + strings.Join(names, "\x00./") + "\x00")
	output, err := command.Output()
	if err != nil && gitExitCode(err) != 1 { // 1 means that Git ignores none of them
		return nil, err
	}
	sources := make(map[string]string)
	fields := strings.Split(string(output), "\x00")
	for ; len(fields) > 4; fields = fields[4:] { // source, line, rule, and path
		if !strings.HasPrefix(fields[2], "!") { // Git also reports a rule that keeps a file visible
			sources[strings.TrimPrefix(fields[3], "./")] = fields[0]
		}
	}
	return sources, nil
}

func hiddenFileViolations(root, artifactsDir string, before loopIgnored) []MachineViolation {
	names, err := newlyHiddenFiles(root, artifactsDir, before)
	if err != nil {
		return []MachineViolation{{Code: "postflight_evidence_missing", Message: err.Error()}}
	}
	if len(names) == 0 {
		return nil
	}
	return []MachineViolation{loopDeliveryViolation("delivery_dirty", "the child left new files that no commit contains and that git status does not show, because of an ignore rule that is new since the loop started and that no commit contains either: "+quoteSomeFiles(names))}
}

// untrackedUnderRules lists the untracked files that rules alone do not hide, and those
// that Git would show if rules and the present .gitignore files were all it had.
func untrackedUnderRules(root, rules string) (unruled, shown []string, err error) {
	dir, err := os.MkdirTemp("", "taskrail-ignore-")
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	file := filepath.Join(dir, "rules")
	if err := os.WriteFile(file, []byte(rules), 0o600); err != nil {
		return nil, nil, err
	}
	list := []string{"ls-files", "-z", "--others", "--exclude-from=" + file}
	first, err := gitCommand(root, list...)
	if err != nil {
		return nil, nil, err
	}
	second, err := gitCommand(root, append(list, "--exclude-per-directory=.gitignore")...)
	return nulFields(first), nulFields(second), err
}

func nulFields(output string) []string {
	return strings.FieldsFunc(output, func(r rune) bool { return r == 0 })
}
