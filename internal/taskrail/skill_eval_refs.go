package taskrail

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// skillEvalAgentRefsFile lies in the raw root, because adoption derives the
// grade again and has no repository to look at. It is separate from
// agent-writes.json, which changes no grade.
const skillEvalAgentRefsFile = "agent-refs.json"

// skillEvalReftableKey stands for HEAD and every ref of a repository in
// Git's reftable format.
const skillEvalReftableKey = "reftable"

// skillEvalReftableName is the form in which Git names a new table. It captures
// the highest update index in the table.
var skillEvalReftableName = regexp.MustCompile(`^0x[0-9a-f]{12,16}-0x([0-9a-f]{12,16})-[0-9a-f]{8}\.ref$`)

// skillEvalAgentRefs is the runner's own record of whether HEAD or a ref moved
// while the agent ran. The Git values in the action facts cannot show that,
// because they surround an action that starts after the agent (T-610).
type skillEvalAgentRefs struct {
	Observed bool `json:"observed"`
	// Reason says why nothing was observed.
	Reason string `json:"reason"`
	// Changed names HEAD and refs. Nil means not observed.
	Changed []string `json:"changed"`
}

// unmoved accepts a missing receipt, because evidence recorded before T-610 has
// none and must keep its grade. The runner gives every arm it executes one.
func (refs *skillEvalAgentRefs) unmoved() bool {
	return refs == nil || refs.Observed && refs.Changed != nil && len(refs.Changed) == 0
}

func (observer *skillEvalAgentObserver) refs() skillEvalAgentRefs {
	switch {
	case observer.refsErr != nil:
		// A file error repeats the raw name, and JSON cannot keep invalid UTF-8.
		return skillEvalAgentRefs{Reason: "read refs: " + strings.ToValidUTF8(observer.refsErr.Error(), "\uFFFD")}
	case observer.refsAfter == nil:
		return skillEvalAgentRefs{Reason: skillEvalAgentNotObserved}
	}
	return skillEvalAgentRefs{Observed: true, Changed: skillEvalChangedRefs(observer.refsBefore, observer.refsAfter)}
}

func skillEvalChangedRefs(before, after map[string]string) []string {
	// Not nil when empty, which would read as unobserved.
	changed := []string{}
	for name, value := range after {
		if previous, existed := before[name]; !existed || previous != value {
			changed = append(changed, name)
		}
	}
	for name := range before {
		if _, exists := after[name]; !exists {
			changed = append(changed, name)
		}
	}
	slices.Sort(changed)
	return changed
}

// skillEvalRepositoryRefs maps HEAD and every ref to its value without starting
// Git, for the reason given at skillEvalAgentObserver. Anything it does not
// understand, such as a .git file that names another directory, is an error and
// never an unchanged ref.
func skillEvalRepositoryRefs(repository string) (map[string]string, error) {
	files := os.DirFS(repository)
	head, err := readSkillEvalGitFile(files, ".git/HEAD")
	if err != nil {
		return nil, err
	}
	refs := map[string]string{"HEAD": strings.TrimSpace(head)}
	// Loose refs first, as Git reads them: packing writes packed-refs before it
	// deletes a loose ref, so a ref that vanishes meanwhile is in packed-refs.
	if err := readSkillEvalLooseRefs(files, refs); err != nil {
		return nil, err
	}
	if err := readSkillEvalPackedRefs(files, refs); err != nil {
		return nil, err
	}
	if err := readSkillEvalReftable(files, refs); err != nil {
		return nil, err
	}
	// Git leaves this HEAD behind when it keeps the refs somewhere else.
	if _, reftable := refs[skillEvalReftableKey]; !reftable && refs["HEAD"] == "ref: refs/heads/.invalid" {
		return nil, errors.New("the repository uses an unknown ref storage")
	}
	for name := range refs {
		if !utf8.ValidString(name) {
			return nil, fmt.Errorf("ref %q is not valid UTF-8", name)
		}
	}
	return refs, nil
}

func readSkillEvalLooseRefs(files fs.FS, refs map[string]string) error {
	return fs.WalkDir(files, ".git/refs", func(path string, entry fs.DirEntry, err error) error {
		// Packing deletes files and empty directories at any time.
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		// A ref name cannot end in .lock; Git writes such a file before a ref.
		if err != nil || entry.IsDir() || strings.HasSuffix(path, ".lock") {
			return err
		}
		value, err := readSkillEvalGitFile(files, path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		refs[strings.TrimPrefix(path, ".git/")] = strings.TrimSpace(value)
		return nil
	})
}

func readSkillEvalPackedRefs(files fs.FS, refs map[string]string) error {
	packed, err := readSkillEvalGitFile(files, ".git/packed-refs")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for line := range strings.Lines(packed) {
		line = strings.TrimSpace(line)
		// A comment, or the object that the annotated tag above points to.
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, "^") {
			continue
		}
		value, name, found := strings.Cut(line, " ")
		if !found {
			return fmt.Errorf("packed-refs has an unexpected line %q", line)
		}
		if _, loose := refs[name]; !loose {
			refs[name] = value
		}
	}
	return nil
}

// readSkillEvalReftable records the highest update index instead of decoding the
// tables. Every ref transaction raises it, and merging tables keeps it.
func readSkillEvalReftable(files fs.FS, refs map[string]string) error {
	list, err := readSkillEvalGitFile(files, ".git/reftable/tables.list")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	tables := strings.Fields(list)
	if len(tables) == 0 {
		return errors.New("reftable lists no table")
	}
	newest := tables[len(tables)-1]
	match := skillEvalReftableName.FindStringSubmatch(newest)
	if match == nil {
		return fmt.Errorf("reftable has an unexpected table name %q", newest)
	}
	refs[skillEvalReftableKey] = match[1]
	return nil
}

// readSkillEvalGitFile refuses links and special files, because the agent can
// point them anywhere and reading a pipe would block.
func readSkillEvalGitFile(files fs.FS, path string) (string, error) {
	info, err := fs.Lstat(files, path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", path)
	}
	data, err := fs.ReadFile(files, path)
	return string(data), err
}

// readSkillEvalAgentRefs returns nil when the arm has no receipt.
func readSkillEvalAgentRefs(rawRoot string) (*skillEvalAgentRefs, error) {
	data, err := readSkillEvalReceipt(rawRoot, skillEvalAgentRefsFile)
	if err != nil || data == nil {
		return nil, err
	}
	var refs skillEvalAgentRefs
	if err := json.Unmarshal(data, &refs); err != nil {
		return nil, fmt.Errorf("decode %s: %w", skillEvalAgentRefsFile, err)
	}
	if canonical, err := skillEvalReceiptBytes(refs); err != nil || !bytes.Equal(data, canonical) {
		return nil, fmt.Errorf("%s is not canonical", skillEvalAgentRefsFile)
	}
	return &refs, nil
}
