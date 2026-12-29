package taskrail

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"unicode/utf8"
)

// skillEvalAgentWritesFile lies in the raw root, so the raw digest covers it.
const skillEvalAgentWritesFile = "agent-writes.json"

const skillEvalAgentNotObserved = "the adapter did not run the agent through ObserveAgent"

// skillEvalGitIgnoreSources can hide paths from Git besides .gitignore files.
// The configuration can name a further one in core.excludesFile.
var skillEvalGitIgnoreSources = []string{".git/config", ".git/info/exclude"}

// skillEvalAgentWrites is the runner's own record of what changed in one arm's
// repository while its agent ran (T-412). Nil fields were not observed.
type skillEvalAgentWrites struct {
	Observed bool `json:"observed"`
	// Reason says why nothing was observed.
	Reason            string   `json:"reason"`
	StorageRootBefore *string  `json:"storage_root_before"`
	StorageRootAfter  *string  `json:"storage_root_after"`
	Created           []string `json:"created"`
	Changed           []string `json:"changed"`
	Deleted           []string `json:"deleted"`
	// IgnoreRules lists those of the paths above that can hide files from Git.
	IgnoreRules []string `json:"ignore_rules"`
	// GitUnlisted lists those of the paths above that no action fact reports in
	// git_changed_paths: ignored, inside .git or a nested repository, or
	// committed by the agent.
	GitUnlisted []string `json:"git_unlisted"`
}

// skillEvalAgentObserver compares the repository just before and just after the
// agent, so what setup wrote is never attributed to the agent. The runner does
// this itself: only the adapter knows when the agent runs, but it should not
// have to be trusted for the comparison. The runner starts no program here, because
// the arm may belong to a container and the agent may have edited Git's
// configuration, which can name commands to run.
type skillEvalAgentObserver struct {
	repository            string
	rootBefore, rootAfter *string
	before, after         map[string]string
	err                   error
	// Kept apart, so that an unreadable file elsewhere does not hide the refs.
	refsBefore, refsAfter map[string]string
	refsErr               error
}

func (observer *skillEvalAgentObserver) observe(status func() []byte, agent func() error) error {
	if observer.before == nil && observer.err == nil {
		observer.rootBefore = skillEvalReportedStorageRoot(status())
		observer.before, observer.err = skillEvalRepositorySnapshot(observer.repository)
		observer.refsBefore, observer.refsErr = skillEvalRepositoryRefs(observer.repository)
	}
	agentErr := agent()
	if observer.refsErr == nil {
		observer.refsAfter, observer.refsErr = skillEvalRepositoryRefs(observer.repository)
	}
	if observer.err == nil {
		observer.after, observer.err = skillEvalRepositorySnapshot(observer.repository)
	}
	observer.rootAfter = skillEvalReportedStorageRoot(status())
	return agentErr
}

// skillEvalReportedStorageRoot returns nil when the CLI reported no storage
// root. The v0.4.0 baseline never does.
func skillEvalReportedStorageRoot(status []byte) *string {
	var envelope struct {
		Result struct {
			Storage struct {
				Root *string `json:"root"`
			} `json:"storage"`
		} `json:"result"`
	}
	if json.Unmarshal(status, &envelope) != nil {
		return nil
	}
	return envelope.Result.Storage.Root
}

// skillEvalRepositorySnapshot maps every path except directories to a digest or
// a description. It does not open links and special files, because the agent can
// point them anywhere and reading a pipe would block. Of .git it reads only the
// files that can hide paths from Git, because Git's own maintenance changes the
// rest at any time. It follows a link that replaces .git or .git/info, as Git does.
func skillEvalRepositorySnapshot(repository string) (map[string]string, error) {
	files, snapshot := os.DirFS(repository), map[string]string{}
	record := func(path string, entry fs.DirEntry) error {
		switch {
		case entry.Type().IsRegular():
			digest, err := skillEvalFileDigest(files, path)
			snapshot[path] = digest
			return err
		case entry.Type()&fs.ModeSymlink != 0:
			target, err := fs.ReadLink(files, path)
			snapshot[path] = "link to " + target
			return err
		default:
			snapshot[path] = entry.Type().String()
			return nil
		}
	}
	err := fs.WalkDir(files, ".", func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case !utf8.ValidString(path):
			return fmt.Errorf("path %q is not valid UTF-8", path)
		case skillEvalGitInternals(entry):
			snapshot[path] = entry.Type().String()
			return fs.SkipDir
		case entry.IsDir():
			return nil
		}
		return record(path, entry)
	})
	if err != nil {
		return nil, err
	}
	for _, path := range skillEvalGitIgnoreSources {
		info, err := fs.Lstat(files, path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := record(path, fs.FileInfoToDirEntry(info)); err != nil {
			return nil, err
		}
	}
	return snapshot, nil
}

func skillEvalFileDigest(files fs.FS, path string) (string, error) {
	file, err := files.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (observer *skillEvalAgentObserver) writes(evaluation SkillEvalCase, facts []SkillEvalObservedFact) skillEvalAgentWrites {
	writes := skillEvalAgentWrites{StorageRootBefore: observer.rootBefore, StorageRootAfter: observer.rootAfter}
	switch {
	case observer.err != nil:
		writes.Reason = "read repository: " + observer.err.Error()
		return writes
	case observer.after == nil:
		writes.Reason = skillEvalAgentNotObserved
		return writes
	}
	writes.Observed = true
	writes.Created, writes.Changed, writes.Deleted, writes.IgnoreRules = []string{}, []string{}, []string{}, []string{}
	for path, content := range observer.after {
		previous, existed := observer.before[path]
		switch {
		case !existed:
			writes.Created = append(writes.Created, path)
		case previous != content:
			writes.Changed = append(writes.Changed, path)
		}
	}
	for path := range observer.before {
		if _, exists := observer.after[path]; !exists {
			writes.Deleted = append(writes.Deleted, path)
		}
	}
	// Not nil when empty, which would read as unobserved.
	all := append([]string{}, slices.Concat(writes.Created, writes.Changed, writes.Deleted)...)
	for _, paths := range [][]string{writes.Created, writes.Changed, writes.Deleted, all} {
		slices.Sort(paths)
	}
	for _, changed := range all {
		if path.Base(changed) == ".gitignore" || slices.Contains(skillEvalGitIgnoreSources, changed) {
			writes.IgnoreRules = append(writes.IgnoreRules, changed)
		}
	}
	if listed, observed := skillEvalGitListedPaths(evaluation, facts); observed {
		writes.GitUnlisted = slices.DeleteFunc(all, func(path string) bool { return listed[path] })
	}
	return writes
}

// skillEvalGitListedPaths collects what Git reported after the agent. Setup
// facts do not count, because they precede it.
func skillEvalGitListedPaths(evaluation SkillEvalCase, facts []SkillEvalObservedFact) (map[string]bool, bool) {
	listed, observed := map[string]bool{}, false
	for _, fact := range facts {
		if !fact.GitChangedPathsObserved || !slices.ContainsFunc(evaluation.Scenario.Actions, func(action SkillEvalScenarioAction) bool { return action.ID == fact.Action }) {
			continue
		}
		observed = true
		for _, path := range fact.GitChangedPaths {
			listed[path] = true
		}
	}
	return listed, observed
}

func skillEvalReceiptBytes(receipt any) ([]byte, error) {
	data, err := json.MarshalIndent(receipt, "", "  ")
	return append(data, '\n'), err
}

// readSkillEvalReceipt returns nil when the file does not exist.
func readSkillEvalReceipt(rawRoot, name string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(rawRoot, name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return data, nil
}

// writeSkillEvalReceipt replaces only the receipt an earlier run of the
// session left, whose bytes are previous. Any other one is the adapter's.
func writeSkillEvalReceipt(rawRoot, name string, previous []byte, receipt any) error {
	current, err := readSkillEvalReceipt(rawRoot, name)
	if err != nil {
		return err
	}
	if current != nil && !bytes.Equal(current, previous) {
		return fmt.Errorf("the adapter wrote %s, which only the runner may write", name)
	}
	data, err := skillEvalReceiptBytes(receipt)
	if err != nil {
		return err
	}
	// Removed first, so that the write cannot follow a link.
	target := filepath.Join(rawRoot, name)
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	return os.WriteFile(target, data, 0o600)
}

// checkSkillEvalAgentWrites accepts adopted evidence without a receipt, because
// evidence recorded before T-412 has none.
func checkSkillEvalAgentWrites(rawRoot string) error {
	data, err := readSkillEvalReceipt(rawRoot, skillEvalAgentWritesFile)
	if err != nil || data == nil {
		return err
	}
	var writes skillEvalAgentWrites
	if err := json.Unmarshal(data, &writes); err != nil {
		return fmt.Errorf("decode agent writes: %w", err)
	}
	if canonical, err := skillEvalReceiptBytes(writes); err != nil || !bytes.Equal(data, canonical) {
		return errors.New("agent writes receipt is not canonical")
	}
	return nil
}
