package taskrail

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/tessariq/taskrail/internal/durablefs"
	"github.com/tessariq/taskrail/internal/repolock"
)

// LoopInvocation is the repository-independent portion of one loop request.
// ParseLoopInvocation validates it before a caller discovers a repository.
type LoopInvocation struct {
	DryRun                    bool
	MaxIterations             int
	Parallel                  int
	WorkspaceRoot             string
	WorkspaceRootSet          bool
	CloneDepth                string
	CloneDepthSet             bool
	KeepWorkspaces            string
	KeepWorkspacesSet         bool
	Delivery                  string
	DeliverySet               bool
	ReviewAdapter             string
	ReviewAdapterSet          bool
	ReviewProtocol            string
	ReviewProtocolSet         bool
	Check                     string
	CheckSet                  bool
	MaxReviewRounds           *int
	Timeout                   *time.Duration
	AllowPromptOverrideSHA256 string
	AllowPromptOverrideSet    bool
	ResultFile                string
	ResultFileSet             bool
	Child                     []string
}

// LoopPreflightSnapshot freezes the byte and Git inputs later loop stages use.
// It deliberately excludes selection, prompt authorization, and child launch.
type LoopPreflightSnapshot struct {
	invocation LoopInvocation
	inputs     map[string][]byte
	git        LoopGitSnapshot
	storage    LoopStorageSnapshot
	review     LoopReviewSnapshot
	lock       LoopLockSnapshot
	rootRefs   map[string][]byte
	gitConfig  map[string]loopGitConfigFile
	hidden     map[string]string // see loopHiddenEdits
	ignored    loopIgnored
	check      *LoopCheck
	prompt     *loopFrozenPrompt // nil until execution freezes it (T-471)
	identities []string          // see loopGitIdentities
}

type LoopGitSnapshot struct {
	Head     string
	Ref      string
	Branch   string
	Clean    bool
	Detached bool
	Status   string
	Refs     map[string]string
	Index    []byte
}

type LoopStorageSnapshot struct {
	Mode string `json:"mode"`
	Root string `json:"root"`
}

type LoopReviewSnapshot struct {
	ConfiguredMaxRounds             int
	EffectiveMaxRounds              int
	Source                          string
	MaxReviewersPerRound            int
	FinalDiffReviewRequiredOnChange bool
}

type LoopLockSnapshot struct {
	Available bool
	Owner     string
}

// loopGitConfigFile retains presence as well as no-follow file evidence so an
// absent configuration file cannot be created between preflight and delivery.
type loopGitConfigFile struct {
	Present  bool
	Bytes    []byte
	Snapshot durablefs.Snapshot
}

func (s LoopPreflightSnapshot) Invocation() LoopInvocation { return cloneLoopInvocation(s.invocation) }

func (s LoopPreflightSnapshot) Inputs() map[string][]byte { return cloneLoopBytes(s.inputs) }

func (s LoopPreflightSnapshot) Git() LoopGitSnapshot {
	out := s.git
	out.Refs = mapsClone(s.git.Refs)
	out.Index = append([]byte{}, s.git.Index...)
	return out
}

func (s LoopPreflightSnapshot) Storage() LoopStorageSnapshot { return s.storage }

func (s LoopPreflightSnapshot) Review() LoopReviewSnapshot { return s.review }

func (s LoopPreflightSnapshot) Lock() LoopLockSnapshot { return s.lock }

func (s LoopPreflightSnapshot) RootRefs() map[string][]byte { return cloneLoopBytes(s.rootRefs) }

func (s LoopPreflightSnapshot) GitConfig() map[string]loopGitConfigFile {
	return cloneLoopGitConfig(s.gitConfig)
}

var loopRootRefName = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// ParseLoopInvocation accepts only the base loop flags. Later stages add their
// own options around this parser rather than weakening its delimiter boundary.
func ParseLoopInvocation(args []string) (LoopInvocation, error) {
	invocation := LoopInvocation{MaxIterations: 1, Parallel: 1, CloneDepth: "1", KeepWorkspaces: "failure", Delivery: "local"}
	dash := -1
	for i, arg := range args {
		if arg == "--" {
			if dash != -1 {
				return LoopInvocation{}, invalidArgumentsf("loop accepts exactly one -- delimiter")
			}
			dash = i
		}
	}
	if dash >= 0 {
		invocation.Child = append([]string{}, args[dash+1:]...)
		args = args[:dash]
	}

	seen := make(map[string]bool)
	for i := 0; i < len(args); i++ {
		name, value, inline := strings.Cut(args[i], "=")
		if !strings.HasPrefix(name, "--") {
			return LoopInvocation{}, invalidArgumentsf("loop argument %q must follow --", args[i])
		}
		if seen[name] {
			return LoopInvocation{}, invalidArgumentsf("loop flag %s is repeated", name)
		}
		seen[name] = true
		switch name {
		case "--dry-run", "--json":
			if inline {
				return LoopInvocation{}, invalidArgumentsf("loop flag %s does not take a value", name)
			}
			if name == "--dry-run" {
				invocation.DryRun = true
			}
		case "--max-iterations", "--parallel", "--workspace-root", "--clone-depth", "--keep-workspaces", "--delivery", "--review-adapter", "--review-protocol", "--check", "--max-review-rounds", "--timeout", "--allow-prompt-override-sha256", "--result-file":
			if !inline {
				i++
				if i == len(args) {
					return LoopInvocation{}, invalidArgumentsf("loop flag %s requires a value", name)
				}
				value = args[i]
			}
			if err := loopApplyValueFlag(&invocation, name, value); err != nil {
				return LoopInvocation{}, err
			}
		default:
			return LoopInvocation{}, invalidArgumentsf("unsupported loop flag %s", name)
		}
	}
	if err := validateParallelInvocation(invocation); err != nil {
		return LoopInvocation{}, err
	}
	if err := loopValidateInvocationMode(invocation, dash >= 0, seen["--json"]); err != nil {
		return LoopInvocation{}, err
	}
	return invocation, nil
}

// loopApplyValueFlag records one value-taking flag the caller has already
// accepted as a loop flag name.
func loopApplyValueFlag(invocation *LoopInvocation, name, value string) error {
	switch name {
	case "--max-iterations":
		n, err := positiveLoopInt(name, value)
		if err != nil {
			return err
		}
		invocation.MaxIterations = n
	case "--parallel":
		n, err := positiveLoopInt(name, value)
		if err != nil {
			return err
		}
		invocation.Parallel = n
	case "--workspace-root":
		invocation.WorkspaceRoot, invocation.WorkspaceRootSet = value, true
	case "--clone-depth":
		if value != "full" {
			if _, err := positiveLoopInt(name, value); err != nil {
				return invalidArgumentsf("--clone-depth must be a positive integer or full")
			}
		}
		invocation.CloneDepth, invocation.CloneDepthSet = value, true
	case "--keep-workspaces":
		if value != "never" && value != "failure" && value != "always" {
			return invalidArgumentsf("--keep-workspaces must be never, failure, or always")
		}
		invocation.KeepWorkspaces, invocation.KeepWorkspacesSet = value, true
	case "--delivery":
		if value != "local" && value != "review" {
			return invalidArgumentsf("--delivery must be local or review")
		}
		invocation.Delivery, invocation.DeliverySet = value, true
	case "--review-adapter":
		invocation.ReviewAdapter, invocation.ReviewAdapterSet = value, true
	case "--review-protocol":
		invocation.ReviewProtocol, invocation.ReviewProtocolSet = value, true
	case "--check":
		invocation.Check, invocation.CheckSet = value, true
	case "--max-review-rounds":
		n, err := positiveLoopInt(name, value)
		if err != nil {
			return err
		}
		if n > 2 {
			return invalidArgumentsf("--max-review-rounds must be between 1 and 2")
		}
		invocation.MaxReviewRounds = &n
	case "--timeout":
		duration, err := time.ParseDuration(value)
		if err != nil || duration <= 0 {
			return invalidArgumentsf("--timeout must be a positive Go duration")
		}
		invocation.Timeout = &duration
	case "--allow-prompt-override-sha256":
		invocation.AllowPromptOverrideSHA256, invocation.AllowPromptOverrideSet = value, true
	case "--result-file":
		if value == "" {
			return invalidArgumentsf("--result-file requires a non-empty path")
		}
		invocation.ResultFile = value
	}
	return nil
}

// loopValidateInvocationMode rejects flags that belong to the other mode:
// dry-run never launches a child, and execution always needs one.
func loopValidateInvocationMode(invocation LoopInvocation, hasDelimiter, jsonOutput bool) error {
	if invocation.DryRun {
		if invocation.ResultFile != "" {
			return invalidArgumentsf("loop --dry-run does not support --result-file")
		}
		if hasDelimiter {
			return invalidArgumentsf("loop --dry-run does not accept a child command")
		}
		return nil
	}
	if !hasDelimiter || len(invocation.Child) == 0 {
		return invalidArgumentsf("loop execution requires a child command after --")
	}
	if jsonOutput {
		return invalidArgumentsf("loop execution does not support --json")
	}
	return nil
}

func positiveLoopInt(name, value string) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n <= 0 {
		return 0, invalidArgumentsf("%s must be a positive integer", name)
	}
	return n, nil
}

// LoopPreflight captures the repository inputs common to dry-run and execution.
// It takes no lock and does not select work, so it cannot change managed state.
func (s *Service) LoopPreflight(invocation LoopInvocation) (LoopPreflightSnapshot, error) {
	invocation = normalizeLoopInvocation(invocation)
	check, err := ResolveLoopArguments(invocation)
	if err != nil {
		return LoopPreflightSnapshot{}, err
	}
	if s.paths.WorktreeRoot == "" || s.paths.GitDir == "" || s.paths.GitCommonDir == "" {
		return LoopPreflightSnapshot{}, WithMachineErrorCode(MachineCodeGitState, errors.New("loop requires a Git worktree"))
	}
	if sourceCheckout(s.paths.ManagedRoot) {
		return LoopPreflightSnapshot{}, WithMachineErrorCode(MachineCodeUnsupported, errors.New("loop execution in the Taskrail source checkout is unsupported"))
	}
	if err := s.RefuseLoopGit(invocation); err != nil {
		return LoopPreflightSnapshot{}, err
	}
	if min(invocation.Parallel, invocation.MaxIterations) > 1 {
		if err := ignoreExportedRepository(); err != nil {
			return LoopPreflightSnapshot{}, WithMachineErrorCode(MachineCodeGitState, err)
		}
	}
	git, err := loopGitSnapshot(s.paths.WorktreeRoot, s.paths.GitDir)
	if err != nil {
		return LoopPreflightSnapshot{}, err
	}
	if !git.Clean {
		return LoopPreflightSnapshot{}, WithMachineErrorCode(MachineCodeGitState, errors.New("loop requires a clean Git worktree"))
	}
	if git.Detached || git.Branch == "" {
		return LoopPreflightSnapshot{}, WithMachineErrorCode(MachineCodeGitState, errors.New("loop requires an attached HEAD"))
	}
	if validation, err := s.Validate(); err != nil {
		return LoopPreflightSnapshot{}, err
	} else if !validation.Valid {
		return LoopPreflightSnapshot{}, WithMachineFailure(MachineFailure{Code: MachineCodeValidationFailed, Violations: validation.Violations}, errors.New("loop requires a valid Taskrail repository"))
	}
	tasks, err := s.loadTasks()
	if err != nil {
		return LoopPreflightSnapshot{}, err
	}
	if len(inProgressTasks(tasks)) != 0 {
		return LoopPreflightSnapshot{}, WithMachineErrorCode(MachineCodeValidationFailed, errors.New("loop requires no in_progress task"))
	}
	if s.paths.Storage.Mode == StorageLocal {
		if err := s.verifyLocalIgnored(); err != nil {
			return LoopPreflightSnapshot{}, WithMachineErrorCode(MachineCodeRepositoryInvalid, err)
		}
	}
	lock, err := repolock.Inspect(s.paths.LockRepository())
	if err != nil {
		return LoopPreflightSnapshot{}, WithMachineErrorCode(MachineCodeLockHeld, fmt.Errorf("%w; %s", err, lockStatusHint))
	}
	if lock.Held {
		return LoopPreflightSnapshot{}, WithMachineErrorCode(MachineCodeLockHeld, fmt.Errorf("loop requires an available repository mutation lock, but %s holds it; %s", lock.Owner.LockID, lockStatusHint))
	}
	inputs, err := loopInputBytes(s.paths)
	if err != nil {
		return LoopPreflightSnapshot{}, err
	}
	rootRefs, err := loopRootRefCandidates(s.paths.GitDir, s.paths.GitCommonDir)
	if err != nil {
		return LoopPreflightSnapshot{}, err
	}
	gitConfig, err := loopGitConfigSnapshot(s.paths.GitDir, s.paths.GitCommonDir)
	if err != nil {
		return LoopPreflightSnapshot{}, err
	}
	hidden, err := loopHiddenEdits(s.paths.WorktreeRoot)
	if err != nil {
		return LoopPreflightSnapshot{}, WithMachineErrorCode(MachineCodeGitState, err)
	}
	ignored, err := loopIgnoredFiles(s.paths.WorktreeRoot)
	if err != nil {
		return LoopPreflightSnapshot{}, WithMachineErrorCode(MachineCodeGitState, err)
	}
	configured, err := loopConfiguredReviewRounds(inputs[filepath.ToSlash(relPath(s.paths.RepoRoot, s.paths.ConfigFile))])
	if err != nil {
		return LoopPreflightSnapshot{}, err
	}
	review := LoopReviewSnapshot{ConfiguredMaxRounds: configured, EffectiveMaxRounds: configured, Source: "config", MaxReviewersPerRound: 3, FinalDiffReviewRequiredOnChange: true}
	if invocation.MaxReviewRounds != nil {
		review.EffectiveMaxRounds = *invocation.MaxReviewRounds
		review.Source = "flag"
	}
	return LoopPreflightSnapshot{invocation: cloneLoopInvocation(invocation), inputs: cloneLoopBytes(inputs), git: cloneLoopGit(git),
		storage: LoopStorageSnapshot{Mode: string(s.paths.Storage.Mode), Root: s.paths.Storage.Root},
		review:  review, lock: LoopLockSnapshot{Available: true}, rootRefs: cloneLoopBytes(rootRefs), gitConfig: cloneLoopGitConfig(gitConfig), hidden: hidden, ignored: ignored, check: check, identities: loopGitIdentities(s.paths.WorktreeRoot)}, nil
}

// ResolveLoopArguments makes the argument refusals that come before repository
// preflight and returns the resolved check. The CLI also calls it before the
// implicit local bootstrap, so that such a refusal changes nothing (T-483).
func ResolveLoopArguments(invocation LoopInvocation) (*LoopCheck, error) {
	if err := ValidateLoopInvocation(invocation); err != nil {
		return nil, err
	}
	if invocation.AllowPromptOverrideSet && invocation.AllowPromptOverrideSHA256 == "" {
		return nil, invalidArgumentsf("--allow-prompt-override-sha256 requires a non-empty SHA-256")
	}
	check, err := resolveLoopCheck(invocation)
	if err != nil {
		return nil, err
	}
	if min(invocation.Parallel, invocation.MaxIterations) > 1 && invocation.Delivery == "review" && check != nil && invocation.ReviewProtocol != "checked-combined-v1" {
		return nil, WithMachineErrorCode(MachineCodeUnsupported, errors.New("parallel review delivery requires explicit --review-protocol checked-combined-v1 and a cooperating schema-2 adapter"))
	}
	return check, nil
}

func normalizeLoopInvocation(invocation LoopInvocation) LoopInvocation {
	if invocation.Parallel == 0 {
		invocation.Parallel = 1
	}
	if invocation.CloneDepth == "" {
		invocation.CloneDepth = "1"
	}
	if invocation.KeepWorkspaces == "" {
		invocation.KeepWorkspaces = "failure"
	}
	if invocation.Delivery == "" {
		invocation.Delivery = "local"
	}
	return invocation
}

// ValidateLoopInvocation rejects repository-independent loop forms before any
// repository discovery, workspace allocation, or adapter invocation.
func ValidateLoopInvocation(invocation LoopInvocation) error {
	if invocation.ResultFileSet && invocation.ResultFile == "" {
		return invalidArgumentsf("--result-file requires a non-empty path")
	}
	if invocation.MaxIterations <= 0 {
		return invalidArgumentsf("--max-iterations must be a positive integer")
	}
	if invocation.MaxReviewRounds != nil && (*invocation.MaxReviewRounds < 1 || *invocation.MaxReviewRounds > 2) {
		return invalidArgumentsf("--max-review-rounds must be between 1 and 2")
	}
	if invocation.Timeout != nil && *invocation.Timeout <= 0 {
		return invalidArgumentsf("--timeout must be a positive Go duration")
	}
	if invocation.DryRun && invocation.ResultFile != "" {
		return invalidArgumentsf("loop --dry-run does not support --result-file")
	}
	if !invocation.DryRun && len(invocation.Child) == 0 {
		return invalidArgumentsf("loop execution requires a child command after --")
	}
	return validateParallelInvocation(invocation)
}

func validateParallelInvocation(invocation LoopInvocation) error {
	if invocation.Parallel <= 0 {
		return invalidArgumentsf("--parallel must be a positive integer")
	}
	if invocation.Parallel > 1 && invocation.MaxIterations > invocation.Parallel {
		return invalidArgumentsf("--max-iterations must not exceed --parallel when --parallel is greater than 1, because one parallel invocation runs exactly one frontier")
	}
	if invocation.CheckSet && invocation.Check == "" {
		return invalidArgumentsf("--check requires an executable path")
	}
	if !invocation.DryRun && min(invocation.Parallel, invocation.MaxIterations) > 1 && invocation.Check == "" {
		return invalidArgumentsf("effective parallel width greater than 1 requires --check")
	}
	if invocation.CloneDepth == "" || (invocation.CloneDepth != "full" && !isPositiveLoopInt(invocation.CloneDepth)) {
		return invalidArgumentsf("--clone-depth must be a positive integer or full")
	}
	if invocation.KeepWorkspaces != "never" && invocation.KeepWorkspaces != "failure" && invocation.KeepWorkspaces != "always" {
		return invalidArgumentsf("--keep-workspaces must be never, failure, or always")
	}
	if invocation.Delivery != "local" && invocation.Delivery != "review" {
		return invalidArgumentsf("--delivery must be local or review")
	}
	if min(invocation.Parallel, invocation.MaxIterations) == 1 {
		if invocation.WorkspaceRootSet || invocation.CloneDepthSet || invocation.KeepWorkspacesSet || invocation.DeliverySet || invocation.ReviewAdapterSet || invocation.ReviewProtocolSet {
			return invalidArgumentsf("parallel-only flags require an effective parallel width greater than 1")
		}
		return nil
	}
	if invocation.Delivery == "review" && !invocation.ReviewAdapterSet {
		return invalidArgumentsf("--delivery review requires exactly one --review-adapter")
	}
	if invocation.Delivery == "local" && invocation.ReviewAdapterSet {
		return invalidArgumentsf("--review-adapter requires --delivery review")
	}
	if invocation.ReviewProtocolSet && (invocation.Delivery != "review" || invocation.ReviewProtocol != "checked-combined-v1") {
		return invalidArgumentsf("--review-protocol requires --delivery review and checked-combined-v1")
	}
	if !invocation.DryRun && invocation.Delivery == "review" && invocation.Timeout == nil {
		return invalidArgumentsf("--delivery review requires --timeout")
	}
	if !invocation.DryRun && invocation.Delivery == "review" && invocation.ResultFile == "" {
		return invalidArgumentsf("--delivery review requires --result-file")
	}
	return nil
}

func isPositiveLoopInt(value string) bool {
	n, err := strconv.Atoi(value)
	return err == nil && n > 0
}

func cloneLoopInvocation(in LoopInvocation) LoopInvocation {
	out := in
	out.Child = append([]string{}, in.Child...)
	if in.MaxReviewRounds != nil {
		n := *in.MaxReviewRounds
		out.MaxReviewRounds = &n
	}
	if in.Timeout != nil {
		duration := *in.Timeout
		out.Timeout = &duration
	}
	return out
}

func cloneLoopGit(in LoopGitSnapshot) LoopGitSnapshot {
	out := in
	out.Refs = mapsClone(in.Refs)
	out.Index = append([]byte{}, in.Index...)
	return out
}

func cloneLoopBytes(in map[string][]byte) map[string][]byte {
	out := make(map[string][]byte, len(in))
	for key, value := range in {
		out[key] = append([]byte{}, value...)
	}
	return out
}

func cloneLoopGitConfig(in map[string]loopGitConfigFile) map[string]loopGitConfigFile {
	out := make(map[string]loopGitConfigFile, len(in))
	for path, config := range in {
		if config.Bytes != nil {
			config.Bytes = append([]byte{}, config.Bytes...)
		}
		out[path] = config
	}
	return out
}

func mapsClone(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func loopGitSnapshot(root, gitDir string) (LoopGitSnapshot, error) {
	bare, err := gitCommand(root, "rev-parse", "--is-bare-repository")
	if err != nil || strings.TrimSpace(bare) != "false" {
		return LoopGitSnapshot{}, WithMachineErrorCode(MachineCodeGitState, errors.New("loop requires a non-bare Git worktree"))
	}
	head, err := gitCommand(root, "rev-parse", "--verify", "HEAD")
	if err != nil || strings.TrimSpace(head) == "" {
		return LoopGitSnapshot{}, WithMachineErrorCode(MachineCodeGitState, errors.New("loop requires a non-unborn HEAD"))
	}
	ref, err := gitCommand(root, "symbolic-ref", "--quiet", "HEAD")
	if err != nil && gitExitCode(err) != 1 {
		// Only exit code 1 means detached. A killed read is no evidence of that.
		return LoopGitSnapshot{}, WithMachineErrorCode(MachineCodeGitState, fmt.Errorf("read Git branch: %w", err))
	}
	ref = strings.TrimSpace(ref)
	status, err := gitCommand(root, "status", "--porcelain=v1", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return LoopGitSnapshot{}, WithMachineErrorCode(MachineCodeGitState, fmt.Errorf("read Git status: %w", err))
	}
	refs, err := loopRefs(root)
	if err != nil {
		return LoopGitSnapshot{}, err
	}
	index, err := loopReadFile(gitDir, "index")
	if err != nil {
		return LoopGitSnapshot{}, WithMachineErrorCode(MachineCodeGitState, fmt.Errorf("snapshot Git index: %w", err))
	}
	snapshot := LoopGitSnapshot{Head: strings.TrimSpace(head), Clean: status == "", Status: status, Refs: refs, Index: index}
	if ref == "" {
		snapshot.Detached = true
	} else {
		snapshot.Ref = ref
		snapshot.Branch = strings.TrimPrefix(ref, "refs/heads/")
	}
	return snapshot, nil
}

func loopRefs(root string) (map[string]string, error) {
	output, err := gitCommand(root, "for-each-ref", "--format=%(refname)%00%(objectname)")
	if err != nil {
		return nil, WithMachineErrorCode(MachineCodeGitState, fmt.Errorf("enumerate Git refs: %w", err))
	}
	refs := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSuffix(output, "\n"), "\n") {
		if line == "" {
			continue
		}
		name, object, ok := strings.Cut(line, "\x00")
		if !ok || name == "" || object == "" {
			return nil, WithMachineErrorCode(MachineCodeGitState, errors.New("Git returned a malformed ref"))
		}
		refs[name] = object
	}
	return refs, nil
}

func loopInputBytes(paths Paths) (map[string][]byte, error) {
	inputs := make(map[string][]byte)
	config := filepath.ToSlash(relPath(paths.RepoRoot, paths.ConfigFile))
	data, err := loopReadFile(paths.RepoRoot, config)
	if err != nil {
		return nil, WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("read loop input %s: %w", config, fsCause(err)))
	}
	inputs[config] = append([]byte{}, data...)
	for _, root := range []string{paths.SpecsDir, paths.PlanningDir, paths.PromptsDir} {
		rel := filepath.ToSlash(relPath(paths.RepoRoot, root))
		if root == paths.PromptsDir {
			if _, err := os.Lstat(root); errors.Is(err, os.ErrNotExist) {
				continue
			}
		}
		if err := collectLoopInputTree(paths.RepoRoot, rel, inputs); err != nil {
			return nil, err
		}
	}
	return inputs, nil
}

func collectLoopInputTree(repo, root string, inputs map[string][]byte) error {
	tree, err := durablefs.ObserveTree(repo, root)
	if err != nil {
		return WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("inspect loop input directory %s: %w", root, err))
	}
	if !tree.Present {
		return WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("loop input directory %s is missing", root))
	}
	for _, entry := range tree.Entries {
		if entry.Directory {
			continue
		}
		file := path.Join(root, entry.Path)
		data, err := loopReadFile(repo, file)
		if err != nil {
			return WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("read loop input %s: %w", file, err))
		}
		inputs[file] = data
	}
	return nil
}

func loopConfiguredReviewRounds(data []byte) (int, error) {
	marker, err := decodeLayoutMarkerStrict(data)
	if err != nil {
		return 0, WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("read loop layout: %w", err))
	}
	if marker.LayoutVersion != layout2Version {
		return 0, WithMachineErrorCode(MachineCodeIncompatibleLayout,
			errors.New("loop requires layout_version 2; upgrade this repository with taskrail init --apply --confirm-quiescent"))
	}
	return marker.ImplementationReviewMaxRounds, nil
}

func loopRootRefCandidates(gitDirs ...string) (map[string][]byte, error) {
	candidates := make(map[string][]byte)
	seen := make(map[string]bool)
	for _, dir := range gitDirs {
		if seen[dir] {
			continue
		}
		seen[dir] = true
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, WithMachineErrorCode(MachineCodeGitState, fmt.Errorf("read Git directory %s: %w", dir, fsCause(err)))
		}
		for _, entry := range entries {
			name := entry.Name()
			// An ordinary commit writes both, MERGE_RR if rerere is on (T-584).
			if name == "COMMIT_EDITMSG" || name == "MERGE_RR" || !loopRootRefName.MatchString(name) {
				continue
			}
			candidate := filepath.Join(dir, name)
			info, err := os.Lstat(candidate)
			if err != nil || !info.Mode().IsRegular() {
				return nil, WithMachineErrorCode(MachineCodeGitState, fmt.Errorf("Git root candidate %s is not regular", candidate))
			}
			data, err := loopReadFile(dir, name)
			if err != nil {
				return nil, WithMachineErrorCode(MachineCodeGitState, fmt.Errorf("read Git root candidate %s: %w", candidate, err))
			}
			candidates[candidate] = data
		}
	}
	return candidates, nil
}

func loopGitConfigSnapshot(gitDirs ...string) (map[string]loopGitConfigFile, error) {
	configs := make(map[string]loopGitConfigFile)
	seen := make(map[string]bool)
	for _, dir := range gitDirs {
		if seen[dir] {
			continue
		}
		seen[dir] = true
		for _, name := range []string{"config", "config.worktree"} {
			config, err := loopGitConfigFileSnapshot(dir, name)
			if err != nil {
				return nil, WithMachineErrorCode(MachineCodeGitState, fmt.Errorf("read Git configuration %s: %w", filepath.Join(dir, name), fsCause(err)))
			}
			configs[filepath.Join(dir, name)] = config
		}
	}
	return configs, nil
}

func loopGitConfigFileSnapshot(dir, name string) (loopGitConfigFile, error) {
	data, snapshot, err := durablefs.ReadFile(dir, name, math.MaxInt64-1)
	if errors.Is(err, fs.ErrNotExist) {
		return loopGitConfigFile{}, nil
	}
	if err != nil {
		return loopGitConfigFile{}, err
	}
	return loopGitConfigFile{Present: true, Bytes: append([]byte{}, data...), Snapshot: snapshot}, nil
}

func loopReadFile(root, file string) ([]byte, error) {
	data, _, err := durablefs.ReadFile(root, file, math.MaxInt64-1)
	if err != nil {
		return nil, err
	}
	return append([]byte{}, data...), nil
}

func sourceCheckout(root string) bool {
	for _, path := range []string{filepath.Join(root, "Taskfile.yml"), filepath.Join(root, "internal", "toolchain", "cmd", "freshcheck")} {
		info, err := os.Lstat(path)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
		if path == filepath.Join(root, "Taskfile.yml") && !info.Mode().IsRegular() {
			return false
		}
		if strings.HasSuffix(path, "freshcheck") && !info.IsDir() {
			return false
		}
	}
	return true
}
