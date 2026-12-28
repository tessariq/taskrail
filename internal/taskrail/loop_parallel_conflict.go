package taskrail

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// loopParallelResolveReplayConflict hands a semantic cherry-pick conflict to an
// integration child and accepts its resolution only when the bound head is
// unchanged, no unmerged paths or marker lines of the replay remain, and the
// planning inputs are staged, valid, and as the replay produced them. Only the
// staged tree then moves on into a rebuilt clone.
func (s *Service) loopParallelResolveReplayConflict(ctx context.Context, invocation LoopInvocation, snapshot LoopPreflightSnapshot, clone *parallelIntegrationClone, commit string, worker *ParallelWorker, replayErr error, replayOutput []byte, stdout, stderr io.Writer) (*ParallelIntegrationChild, error) {
	root, head := clone.root, clone.head
	service, prepareErr := prepareParallelSemanticConflict(root)
	if prepareErr != nil {
		return nil, fmt.Errorf("prepare semantic replay conflict: %w", prepareErr)
	}
	plan, planErr := readParallelReplayedPlan(service)
	if planErr != nil {
		return nil, planErr
	}
	binding, bindingErr := parallelConflictBinding(root, worker)
	if bindingErr != nil {
		return nil, bindingErr
	}
	unresolved := fmt.Errorf("replay candidate %s: %w: %s", commit, replayErr, strings.TrimSpace(string(replayOutput)))
	if len(binding.conflictPaths) == 0 {
		// Git failed before it merged, for example because of a merge driver, so
		// the plan above lacks the worker's changes.
		return nil, unresolved
	}
	markers, markersErr := readParallelReplayMarkers(root, commit, binding.conflictPaths)
	if markersErr != nil {
		return nil, markersErr
	}
	child, childErr := s.runParallelIntegrationChild(ctx, invocation, snapshot, root, worker, binding, stdout, stderr)
	if childErr != nil {
		return child, childErr
	}
	currentHead, headErr := gitCommand(root, "rev-parse", "HEAD")
	if headErr != nil {
		return child, fmt.Errorf("read integration head after conflict child: %w", headErr)
	}
	if strings.TrimSpace(currentHead) != head {
		return child, parallelRejection{fmt.Errorf("conflict child changed bound integration head %s", head)}
	}
	conflicts, conflictsErr := parallelConflictedFiles(root)
	if child.Outcome != "pass" || len(conflicts) != 0 {
		return child, parallelRejection{unresolved}
	}
	if conflictsErr != nil {
		return child, conflictsErr
	}
	if err := plan.requireUnchanged(); err != nil {
		return child, err
	}
	if _, err := prepareParallelCandidateCommit(root); err != nil {
		return child, err
	}
	if err := clone.rebuildWithStagedTree(); err != nil {
		return child, err
	}
	// Until the rebuild, a hook or replace ref of the child could still change or
	// hide the plan or a file with markers.
	if err := plan.requireUnchanged(); err != nil {
		return child, err
	}
	return child, markers.requireGone()
}

// parallelReplayMarkers holds the conflict marker lines that Git wrote during a
// replay. A resolution must not contain them, although git add takes them (T-592).
type parallelReplayMarkers struct {
	worktree string
	written  map[string]bool
}

// readParallelReplayMarkers runs before the conflict child. Git's own merge
// invents no other lines, so a line shaped like a marker is Git's unless the
// candidate, its parent, or HEAD has it in a file that the replay changed. The
// unmerged index entries cannot tell, because they already contain markers when
// both sides rename a file.
func readParallelReplayMarkers(root, candidate string, conflicts []string) (parallelReplayMarkers, error) {
	markers := parallelReplayMarkers{worktree: root, written: map[string]bool{}}
	// Before 2.34, Git leaves a conflict only in an untracked file such as
	// name~HEAD if a directory has its name. Nothing else is untracked yet.
	untracked, err := gitCommand(root, "ls-files", "-z", "--others")
	if err != nil {
		return markers, fmt.Errorf("list files of a replay conflict: %w", err)
	}
	for _, file := range append(strings.Split(untracked, "\x00"), conflicts...) {
		name := filepath.Join(root, filepath.FromSlash(file))
		// Not a file: a submodule, a link, or a path that the replay removed.
		if info, err := os.Lstat(name); err != nil || !info.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return markers, fmt.Errorf("read replay conflict: %w", err)
		}
		for _, line := range conflictMarkerLines(data) {
			markers.written[line] = true
		}
	}
	if len(markers.written) == 0 {
		return markers, nil
	}
	before, after, err := changedParallelBlobs(root, "diff-tree", "-r", candidate+"^", candidate)
	if err != nil {
		return markers, err
	}
	head, _, err := changedParallelBlobs(root, "diff-index", "--cached", "HEAD")
	if err != nil {
		return markers, err
	}
	return markers, markers.exempt(slices.Concat(before, after, head))
}

func (m parallelReplayMarkers) exempt(blobs []parallelBlob) error {
	return visitParallelBlobs(m.worktree, blobs, func(_ string, data []byte) {
		for _, line := range conflictMarkerLines(data) {
			delete(m.written, line)
		}
	})
}

// requireGone reads every file that the resolution changes, because a child can
// move or copy unresolved text into another one.
func (m parallelReplayMarkers) requireGone() error {
	if len(m.written) == 0 {
		return nil
	}
	before, after, err := changedParallelBlobs(m.worktree, "diff-index", "--cached", "HEAD")
	if err != nil {
		return err
	}
	// The child may also edit a file that the replay did not change.
	if err := m.exempt(before); err != nil {
		return err
	}
	var files []string
	err = visitParallelBlobs(m.worktree, after, func(file string, data []byte) {
		if slices.ContainsFunc(conflictMarkerLines(data), func(line string) bool { return m.written[line] }) {
			files = append(files, file)
		}
	})
	if err != nil {
		return err
	}
	if len(files) != 0 {
		return parallelRejection{fmt.Errorf("the conflict child staged conflict markers that Git wrote during the replay: %s", strings.Join(files, ", "))}
	}
	return nil
}

// conflictMarkerLines returns the lines shaped like a conflict marker, without
// their line ending. The conflict-marker-size attribute allows any length, and a
// merge driver may omit the label.
func conflictMarkerLines(data []byte) []string {
	var lines []string
	for line := range bytes.Lines(data) {
		if !strings.Contains("<|=>", string(line[:1])) {
			continue
		}
		line = bytes.TrimRight(line, "\r\n")
		label := bytes.TrimLeft(line, string(line[:1]))
		if len(label) == 0 || line[0] != '=' && label[0] == ' ' {
			lines = append(lines, string(line))
		}
	}
	return lines
}

type parallelBlob struct{ file, id string }

// changedParallelBlobs lists both versions of each file in a raw Git diff.
func changedParallelBlobs(root, command string, args ...string) (before, after []parallelBlob, err error) {
	// Replace refs could show other content than the commits have.
	output, err := gitCommand(root, append([]string{"--no-replace-objects", command, "-z", "--no-renames"}, args...)...)
	if err != nil {
		return nil, nil, fmt.Errorf("list files changed around a replay conflict: %w", err)
	}
	fields := strings.Split(output, "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		// ":oldmode newmode oldid newid status"
		entry := strings.Fields(strings.TrimPrefix(fields[i], ":"))
		if len(entry) != 5 {
			return nil, nil, fmt.Errorf("list files changed around a replay conflict: unexpected entry %q", fields[i])
		}
		// Only regular files. An absent version has mode 0.
		if strings.HasPrefix(entry[0], "100") {
			before = append(before, parallelBlob{fields[i+1], entry[2]})
		}
		if strings.HasPrefix(entry[1], "100") {
			after = append(after, parallelBlob{fields[i+1], entry[3]})
		}
	}
	return before, after, nil
}

// visitParallelBlobs reads all blobs with one Git process and holds one at a
// time, so many or large files stay cheap.
func visitParallelBlobs(root string, blobs []parallelBlob, visit func(file string, data []byte)) error {
	if len(blobs) == 0 {
		return nil
	}
	var ids strings.Builder
	for _, blob := range blobs {
		ids.WriteString(blob.id + "\n")
	}
	command := exec.Command("git", "-C", root, "--no-replace-objects", "cat-file", "--batch")
	command.Env, command.Stdin = readOnlyGitEnvironment(), strings.NewReader(ids.String())
	stdout, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	if err := command.Start(); err != nil {
		return fmt.Errorf("read files of a replay conflict: %w", err)
	}
	reader := bufio.NewReader(stdout)
	for _, blob := range blobs {
		var data []byte
		if data, err = readBatchedBlob(reader); err != nil {
			_ = command.Process.Kill()
			break
		}
		visit(blob.file, data)
	}
	if err = errors.Join(err, command.Wait()); err != nil {
		return fmt.Errorf("read files of a replay conflict: %w", err)
	}
	return nil
}

func readBatchedBlob(reader *bufio.Reader) ([]byte, error) {
	header, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	var id, kind string
	var size int
	if _, err := fmt.Sscanf(header, "%s %s %d", &id, &kind, &size); err != nil {
		return nil, fmt.Errorf("unexpected answer %q", strings.TrimSpace(header))
	}
	data := make([]byte, size+1) // Git ends each blob with a line break.
	_, err = io.ReadFull(reader, data)
	return data[:size], err
}
