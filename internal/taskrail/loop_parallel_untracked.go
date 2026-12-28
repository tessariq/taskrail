package taskrail

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const gitlinkMode = "160000"

// sourceUntracked lists the untracked files of the source, ignored ones too unless
// options exclude them. A nested repository is one entry that ends in a slash.
func (s *Service) sourceUntracked(ctx context.Context, options ...string) ([]string, error) {
	output, err := rereadInterrupted(ctx, func() (string, error) {
		return gitCommand(s.paths.WorktreeRoot, append([]string{"ls-files", "-z", "--others"}, options...)...)
	})
	if err != nil {
		return nil, fmt.Errorf("list untracked files: %w", err)
	}
	return strings.FieldsFunc(output, func(r rune) bool { return r == 0 }), nil
}

// refuseUntrackedLoss fails if a fast-forward from base to head would overwrite or
// remove one of the untracked files. Git alone does not protect them: in a sparse
// checkout it overwrites them whatever its options say, and it deletes what a
// replaced submodule contains and any other repository below a replaced directory (T-553).
func (s *Service) refuseUntrackedLoss(ctx context.Context, untracked []string, base, head string) error {
	fold, err := s.gitPathFold(ctx)
	if err != nil {
		return err
	}
	changes, err := rereadInterrupted(ctx, func() (string, error) {
		return gitCommand(s.paths.WorktreeRoot, "diff-tree", "-r", "-z", "--no-renames", "--ignore-submodules=none", base, head)
	})
	if err != nil {
		return fmt.Errorf("list the paths to publish: %w", err)
	}
	written := make(map[string]bool) // true if the path becomes a file, false for a submodule
	parents := make(map[string]bool)
	removed := make(map[string]string)
	var added []string
	fields := strings.Split(changes, "\x00")
	for i := 0; i+1 < len(fields); i += 2 { // ":<old mode> <new mode> <old object> <new object> <status>", then the path
		oldMode, newMode, file := fields[i][1:7], fields[i][8:14], fields[i+1]
		if oldMode == gitlinkMode {
			entries, err := os.ReadDir(filepath.Join(s.paths.WorktreeRoot, filepath.FromSlash(file)))
			if len(entries) != 0 || err != nil && !errors.Is(err, os.ErrNotExist) {
				untracked = append(untracked, file+"/")
			}
		}
		if newMode == "000000" {
			removed[fold(file)] = file
			continue
		}
		if oldMode == "000000" {
			added = append(added, file)
		}
		if newMode != gitlinkMode {
			nested, err := nestedRepositories(s.paths.WorktreeRoot, file)
			if err != nil {
				return err
			}
			untracked = append(untracked, nested...)
		}
		written[fold(file)] = newMode != gitlinkMode
		for dir := path.Dir(fold(file)); dir != "."; dir = path.Dir(dir) {
			parents[dir] = true
		}
	}
	for _, file := range added {
		if blocking := fileInTheWay(s.paths.WorktreeRoot, file, func(name string) string { return removed[fold(name)] }); blocking != "" {
			untracked = append(untracked, blocking)
		}
	}
	lost := func(file string) bool {
		file, directory := strings.CutSuffix(fold(file), "/")
		if _, ok := written[file]; ok && !directory || parents[file] {
			return true
		}
		for ; file != "."; file = path.Dir(file) {
			if written[file] {
				return true
			}
		}
		return false
	}
	return untrackedLossError(untracked, lost)
}

// fileInTheWay returns file, or the parent of it, that is now something other than a
// directory and that no tracked path accounts for. Git's list lacks what is in a
// directory that it cannot read, and a file that differs from a tracked one only in
// letter case. removed names the tracked path that head lacks, if any.
func fileInTheWay(root, file string, removed func(string) string) string {
	for end := range len(file) + 1 {
		if end < len(file) && file[end] != '/' {
			continue
		}
		name := file[:end]
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			return ""
		}
		if info.IsDir() {
			continue
		}
		tracked, err := os.Lstat(filepath.Join(root, filepath.FromSlash(removed(name))))
		if err == nil && os.SameFile(tracked, info) {
			return ""
		}
		return name
	}
	return ""
}

// nestedRepositories lists the directories at or below file that hold a .git, which
// Git never lists as untracked. It finds none unless file is a directory now. What it
// cannot read, Git cannot replace either, but would notice only halfway.
func nestedRepositories(root, file string) ([]string, error) {
	top := filepath.Join(root, filepath.FromSlash(file))
	info, err := os.Lstat(top)
	if err != nil && !errors.Is(err, os.ErrPermission) || err == nil && !info.IsDir() {
		return nil, nil
	}
	var repositories []string
	err = filepath.WalkDir(top, func(name string, entry os.DirEntry, err error) error {
		if err != nil || !strings.EqualFold(entry.Name(), ".git") {
			return err
		}
		repositories = append(repositories, filepath.ToSlash(relPath(root, filepath.Dir(name)))+"/")
		if entry.IsDir() {
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("look for untracked files below %s: %w", file, err)
	}
	return repositories, nil
}

func untrackedLossError(untracked []string, lost func(string) bool) error {
	var names []string
	for _, file := range untracked {
		if lost(file) {
			names = append(names, file)
		}
	}
	if len(names) == 0 {
		return nil
	}
	slices.Sort(names)
	names = slices.Compact(names)
	return fmt.Errorf("the fast-forward would overwrite or remove untracked files of the source, which Git may ignore: %s; move them out of the way before you publish this work", quoteSomeFiles(names))
}

func quoteSomeFiles(names []string) string {
	const limit = 20
	quoted := make([]string, min(len(names), limit))
	for i := range quoted {
		quoted[i] = fmt.Sprintf("%q", names[i])
	}
	list := strings.Join(quoted, ", ")
	if len(names) > limit {
		list += fmt.Sprintf(", and %d more", len(names)-limit)
	}
	return list
}

// gitPathFold maps the paths that are one file in the source to one spelling.
func (s *Service) gitPathFold(ctx context.Context) (func(string) string, error) {
	value, err := rereadInterrupted(ctx, func() (string, error) {
		return gitCommand(s.paths.WorktreeRoot, "config", "--type=bool", "--default=false", "--get", "core.ignoreCase")
	})
	if err != nil {
		return nil, fmt.Errorf("read core.ignoreCase: %w", err)
	}
	if strings.TrimSpace(value) == "true" {
		return strings.ToLower, nil
	}
	return func(file string) string { return file }, nil
}

// onlyUnhidden reports whether status, taken after the fast-forward, lists nothing
// but files that were untracked before it. The published commits can remove an ignore
// rule; the user's files that it hid are then visible, not damage (T-553).
func (s *Service) onlyUnhidden(ctx context.Context, status string, untracked []string) bool {
	for line := range strings.Lines(status) {
		if !strings.HasPrefix(line, "?? ") {
			return false
		}
	}
	if status == "" {
		return true
	}
	before := make(map[string]bool, len(untracked))
	for _, file := range untracked {
		before[file] = true
	}
	visible, err := s.sourceUntracked(ctx, "--exclude-standard")
	return err == nil && !slices.ContainsFunc(visible, func(file string) bool { return !before[file] })
}
