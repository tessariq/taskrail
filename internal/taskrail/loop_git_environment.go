package taskrail

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// RefuseLoopGit stops a loop that the installed Git cannot finish, or that it would
// run in another repository. The CLI also calls it before the implicit local
// bootstrap, so that such a refusal changes nothing.
func (s *Service) RefuseLoopGit(invocation LoopInvocation) error {
	if s.paths.WorktreeRoot == "" {
		return nil
	}
	// The same lookup and environment as every other Git command of the loop. If this
	// one fails, a check that needs the repository says why.
	version, err := gitCommand(s.paths.WorktreeRoot, "version")
	if err == nil {
		if err := refuseOldLoopGit(version, invocation); err != nil {
			return err
		}
	}
	return s.refuseRedirectedLoop(invocation)
}

var gitVersionText = regexp.MustCompile(`(?m)^git version ((\d+)\.(\d+).*)$`)

// refuseOldLoopGit compares the output of git version with the oldest Git that
// finishes such a loop, found by running releases on both sides of each limit (T-572):
//
//   - Before 2.29, git fetch lacks --no-write-fetch-head and --no-auto-maintenance.
//   - Before 2.15, Git ignores GIT_OPTIONAL_LOCKS. After a check that changed only
//     timestamps, Taskrail's own git status then rewrites the index, and the check
//     is blamed for it.
//   - Before 2.11, git status lacks --porcelain=v1.
//
// A version that cannot be read stops nothing.
func refuseOldLoopGit(version string, invocation LoopInvocation) error {
	mode, needed := "a sequential loop", 11
	switch {
	case min(invocation.Parallel, invocation.MaxIterations) > 1:
		mode, needed = "a parallel loop", 29
	case invocation.Check != "":
		mode, needed = "a sequential loop with --check", 15
	}
	found := gitVersionText.FindStringSubmatch(version)
	if found == nil {
		return nil
	}
	major, majorErr := strconv.Atoi(found[2])
	minor, minorErr := strconv.Atoi(found[3])
	if majorErr != nil || minorErr != nil || major > 2 || major == 2 && minor >= needed {
		return nil
	}
	return WithMachineErrorCode(MachineCodeUnsupported, fmt.Errorf("%s needs Git 2.%d or later, but the git in PATH is version %s", mode, needed, strings.TrimSpace(found[1])))
}

// refuseRedirectedLoop stops a sequential loop, one with an effective width of
// one, whose exported variables make Git use anything but the discovered
// repository: its child would commit elsewhere, and the loop's own checks would
// read the same wrong place (T-478). Variables that name the source stay, because
// a hook exports them and children work in the source itself, so the paths Git
// resolves are compared, not the values. Git runs in the worktree root here, as it
// does for every child and check, so a relative value resolves alike for all.
//
// GIT_ALTERNATE_OBJECT_DIRECTORIES only adds objects to read, and GIT_NAMESPACE
// leaves local refs alone, so neither can redirect a commit.
func (s *Service) refuseRedirectedLoop(invocation LoopInvocation) error {
	root, gitDir, commonDir := s.paths.WorktreeRoot, s.paths.GitDir, s.paths.GitCommonDir
	if min(invocation.Parallel, invocation.MaxIterations) > 1 {
		return nil
	}
	var redirecting []string
	for _, location := range []struct {
		variable   string
		discovered string
		query      []string
	}{
		{"GIT_DIR", gitDir, []string{"--absolute-git-dir"}},
		{"GIT_WORK_TREE", root, []string{"--show-toplevel"}},
		{"GIT_COMMON_DIR", commonDir, []string{"--git-common-dir"}},
		{"GIT_INDEX_FILE", filepath.Join(gitDir, "index"), []string{"--git-path", "index"}},
		{"GIT_OBJECT_DIRECTORY", filepath.Join(commonDir, "objects"), []string{"--git-path", "objects"}},
	} {
		if _, exported := os.LookupEnv(location.variable); !exported {
			continue
		}
		resolved, err := gitCommand(root, append([]string{"rev-parse"}, location.query...)...)
		if err != nil {
			return unresolvedGitError(err)
		}
		resolved = strings.TrimRight(resolved, "\r\n")
		if !filepath.IsAbs(resolved) {
			resolved = filepath.Join(root, resolved)
		}
		if !sameGitLocation(resolved, location.discovered) {
			redirecting = append(redirecting, location.variable)
		}
	}
	refVariables, err := s.refStoreRedirections()
	if err != nil {
		return unresolvedGitError(err)
	}
	redirecting = append(redirecting, refVariables...)
	if len(redirecting) == 0 {
		return nil
	}
	slices.Sort(redirecting)
	return WithMachineErrorCode(MachineCodeGitState, fmt.Errorf("sequential loop requires Git to use the repository at %s, but these exported variables direct it elsewhere: %s",
		root, strings.Join(slices.Compact(redirecting), ", ")))
}

// unresolvedGitError names every candidate, because Git reports one unusable
// value for whichever location it is asked about.
func unresolvedGitError(err error) error {
	names := slices.DeleteFunc([]string{"GIT_COMMON_DIR", "GIT_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_REFERENCE_BACKEND", "GIT_WORK_TREE"}, func(name string) bool {
		_, exported := os.LookupEnv(name)
		return !exported
	})
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exit.Stderr)))
	}
	return WithMachineErrorCode(MachineCodeGitState, fmt.Errorf("Git cannot resolve the repository; check exported %s: %w", strings.Join(names, ", "), err))
}

// sameGitLocation follows links. Two names of one index inode are still
// different locations, because Git replaces the index instead of rewriting it.
func sameGitLocation(resolved, discovered string) bool {
	resolved, resolvedErr := physicalFile(resolved)
	discovered, discoveredErr := filepath.EvalSymlinks(discovered)
	if resolvedErr != nil || discoveredErr != nil {
		return false
	}
	info, err := os.Stat(discovered)
	if err != nil {
		return false
	}
	if !info.IsDir() {
		return filepath.Base(resolved) == filepath.Base(discovered) && sameGitLocation(filepath.Dir(resolved), filepath.Dir(discovered))
	}
	other, err := os.Stat(resolved)
	return err == nil && os.SameFile(info, other)
}

// refStoreRedirections compares the ref store with the one the source configures,
// because no Git command reports where refs are kept. GIT_REFERENCE_BACKEND, new
// in Git 2.54, replaces it. If the store has a path, Git also looks for a linked
// worktree's HEAD there by the last name in GIT_DIR, so a link to the right Git
// directory can select another worktree's branch.
func (s *Service) refStoreRedirections() ([]string, error) {
	gitDir, commonDir := s.paths.GitDir, s.paths.GitCommonDir
	backend, backendExported := os.LookupEnv("GIT_REFERENCE_BACKEND")
	_, gitDirExported := os.LookupEnv("GIT_DIR")
	gitDirSelects := gitDirExported && gitDir != commonDir
	if !backendExported && !gitDirSelects {
		return nil, nil
	}
	configured, err := gitCommand(s.paths.WorktreeRoot, "config", "--file", filepath.Join(commonDir, "config"), "--get", "extensions.refStorage")
	if err != nil && gitExitCode(err) != 1 {
		return nil, err
	}
	configured = strings.TrimRight(configured, "\r\n")
	if configured == "" {
		configured = "files"
	}
	var redirecting []string
	if backendExported {
		format, store := gitRefStore(backend, commonDir)
		configuredFormat, configuredStore := gitRefStore(configured, commonDir)
		if format != configuredFormat || !sameGitLocation(store, configuredStore) {
			redirecting = append(redirecting, "GIT_REFERENCE_BACKEND")
		}
	} else {
		backend = configured
	}
	if gitDirSelects && strings.Contains(backend, "://") {
		used, err := gitCommand(s.paths.WorktreeRoot, "rev-parse", "--git-dir")
		if err != nil {
			return nil, err
		}
		used = strings.TrimRight(used, "\r\n")
		if used[strings.LastIndex(used, "/")+1:] != filepath.Base(gitDir) {
			redirecting = append(redirecting, "GIT_DIR")
		}
	}
	return redirecting, nil
}

// gitRefStore reads <format>[://<path>] as Git does: a relative or missing path
// starts at the common directory.
func gitRefStore(value, commonDir string) (format, store string) {
	format, store, _ = strings.Cut(value, "://")
	if !filepath.IsAbs(store) {
		store = filepath.Join(commonDir, store)
	}
	return format, store
}
