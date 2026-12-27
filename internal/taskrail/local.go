package taskrail

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// LocalGitSnapshot is the nullable branch and commit pair captured from one Git
// worktree. It intentionally has no storage or lock identity fields.
type LocalGitSnapshot struct {
	Branch *string `json:"branch"`
	Head   *string `json:"head"`
}

type LocalExclusion struct {
	Path      string `json:"path"`
	Source    string `json:"source"`
	Effective bool   `json:"effective"`
}

type LocalViolation struct {
	Code    string  `json:"code"`
	Message string  `json:"message"`
	Path    *string `json:"path"`
}

// LocalStatusResult is the local storage inspection contract. Managed semantic
// paths remain logical; only physical operational roots are reported here.
type LocalStatusResult struct {
	Mode           string           `json:"mode"`
	StorageRoot    string           `json:"storage_root"`
	LogicalRoot    string           `json:"logical_root"`
	WorktreeRoot   string           `json:"worktree_root"`
	GitCommonDir   string           `json:"git_common_dir"`
	Origin         LocalGitSnapshot `json:"origin"`
	Current        LocalGitSnapshot `json:"current"`
	Drift          string           `json:"drift"`
	Exclusions     []LocalExclusion `json:"exclusions"`
	PromotionReady bool             `json:"promotion_ready"`
	Violations     []LocalViolation `json:"violations"`
}

// LocalPathResult reports the physical paths external producers may use beside
// the logical namespaces Taskrail continues to persist.
type LocalPathResult struct {
	Mode         string `json:"mode"`
	ConfigPath   string `json:"config_path"`
	StorageRoot  string `json:"storage_root"`
	SpecsDir     string `json:"specs_dir"`
	PlanningDir  string `json:"planning_dir"`
	PromptsDir   string `json:"prompts_dir"`
	ArtifactsDir string `json:"artifacts_dir"`
	RuntimeDir   string `json:"runtime_dir"`
}

type localInspectionSnapshot struct {
	marker  []byte
	origin  []byte
	exclude []byte
	current LocalGitSnapshot
}

// LocalStatus observes the initialized local context without creating any
// operational state. It rechecks every input before returning so callers never
// receive a report assembled from two repository snapshots.
func (s *Service) LocalStatus() (LocalStatusResult, error) {
	before, origin, excludePath, err := s.localInspectionSnapshot()
	if err != nil {
		return LocalStatusResult{}, err
	}
	exclusions, violations, err := s.localExclusions(string(before.exclude))
	if err != nil {
		return LocalStatusResult{}, err
	}
	violations = sortedByContractKey(append(violations, s.promotionViolations()...), func(v LocalViolation) []string {
		return []string{v.Code, nullLast(v.Path), v.Message}
	})
	result := LocalStatusResult{
		Mode: string(StorageLocal), StorageRoot: s.paths.Storage.Root,
		LogicalRoot: s.paths.ManagedRoot, WorktreeRoot: s.paths.WorktreeRoot,
		GitCommonDir: s.paths.GitCommonDir, Origin: LocalGitSnapshot{Branch: origin.Branch, Head: origin.Head},
		Current: before.current, Drift: s.localDrift(origin, before.current),
		Exclusions: exclusions, PromotionReady: len(violations) == 0, Violations: violations,
	}
	after, _, afterExcludePath, err := s.localInspectionSnapshot()
	if err != nil {
		return LocalStatusResult{}, err
	}
	if excludePath != afterExcludePath || !sameLocalInspection(before, after) {
		return LocalStatusResult{}, WithMachineErrorCode(MachineCodeRepositoryInvalid,
			fmt.Errorf("local inspection inputs changed before output"))
	}
	return result, nil
}

// promotionViolations asks the preview, so that a promotion which it refuses is never
// reported as ready (T-541).
func (s *Service) promotionViolations() []LocalViolation {
	_, err := s.buildLocalPromotionCandidate("", false)
	if err == nil {
		return nil
	}
	failure := MachineFailureFor(err)
	if len(failure.Violations) == 0 {
		// The envelope refuses the raw bytes of a path that is not UTF-8.
		return []LocalViolation{{Code: failure.Code, Message: strings.ToValidUTF8(err.Error(), "\uFFFD")}}
	}
	var violations []LocalViolation
	for _, violation := range failure.Violations {
		violations = append(violations, LocalViolation{Code: violation.Code, Message: violation.Message, Path: violation.Path})
	}
	return violations
}

// LocalPath reports the active local mapping. Its physical values are read from
// the discovered context, never reconstructed from the logical namespaces.
func (s *Service) LocalPath() (LocalPathResult, error) {
	if err := s.requireLocalStorage(); err != nil {
		return LocalPathResult{}, err
	}
	before, err := os.ReadFile(s.paths.ConfigFile)
	if err != nil {
		return LocalPathResult{}, WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("read local layout marker: %w", err))
	}
	if err := s.validateLocalMarker(before); err != nil {
		return LocalPathResult{}, err
	}
	result := LocalPathResult{
		Mode: string(StorageLocal), ConfigPath: relPath(s.paths.RepoRoot, s.paths.ConfigFile),
		StorageRoot: relPath(s.paths.RepoRoot, s.paths.StorageRoot),
		SpecsDir:    s.paths.LogicalSpecsDir, PlanningDir: s.paths.LogicalPlanningDir,
		PromptsDir:   relPath(s.paths.RepoRoot, s.paths.PromptsDir),
		ArtifactsDir: relPath(s.paths.RepoRoot, s.paths.ArtifactsDir),
		RuntimeDir:   relPath(s.paths.RepoRoot, s.paths.RuntimeDir),
	}
	after, err := os.ReadFile(s.paths.ConfigFile)
	if err != nil {
		return LocalPathResult{}, WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("recheck local layout marker: %w", err))
	}
	if err := s.validateLocalMarker(after); err != nil {
		return LocalPathResult{}, err
	}
	if !bytes.Equal(before, after) {
		return LocalPathResult{}, WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("local layout marker changed before output"))
	}
	return result, nil
}

func (s *Service) requireLocalStorage() error {
	if err := s.paths.ensureStorageCapability(); err != nil {
		return err
	}
	if s.paths.Storage.Mode != StorageLocal {
		return WithMachineErrorCode(MachineCodeUnsupported, fmt.Errorf("local inspection requires initialized local storage"))
	}
	return nil
}

func (s *Service) localInspectionSnapshot() (localInspectionSnapshot, localOrigin, string, error) {
	if err := s.requireLocalStorage(); err != nil {
		return localInspectionSnapshot{}, localOrigin{}, "", err
	}
	marker, err := os.ReadFile(s.paths.ConfigFile)
	if err != nil {
		return localInspectionSnapshot{}, localOrigin{}, "", WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("read local layout marker: %w", err))
	}
	if err := s.validateLocalMarker(marker); err != nil {
		return localInspectionSnapshot{}, localOrigin{}, "", err
	}
	origin, originBytes, err := s.readLocalOrigin()
	if err != nil {
		return localInspectionSnapshot{}, localOrigin{}, "", err
	}
	excludePath, err := localExcludePath(s.paths)
	if err != nil {
		return localInspectionSnapshot{}, localOrigin{}, "", WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("resolve local exclusion: %w", err))
	}
	exclude, err := os.ReadFile(excludePath)
	if err != nil {
		return localInspectionSnapshot{}, localOrigin{}, "", WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("read local exclusion: %w", err))
	}
	return localInspectionSnapshot{marker: marker, origin: originBytes, exclude: exclude, current: gitSnapshot(s.paths.WorktreeRoot)}, origin, excludePath, nil
}

// readLocalOrigin returns the origin record of this worktree and its exact bytes.
func (s *Service) readLocalOrigin() (localOrigin, []byte, error) {
	data, err := os.ReadFile(filepath.Join(s.paths.RuntimeDir, "origin.json"))
	if err != nil {
		return localOrigin{}, nil, WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("read local origin: %w", err))
	}
	origin, err := decodeLocalOrigin(data)
	if err != nil {
		return localOrigin{}, nil, WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("decode local origin: %w", err))
	}
	if origin.WorktreeRoot != s.paths.WorktreeRoot || origin.GitCommonDir != s.paths.GitCommonDir {
		return localOrigin{}, nil, WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("local origin does not match the effective Git worktree"))
	}
	return origin, data, nil
}

// gitSnapshot reads both sides of every drift comparison. It shortens the branch
// itself, because `symbolic-ref --short` returns `heads/main` once a tag `main` exists.
// Bytes that are not UTF-8 become U+FFFD, as in the JSON origin record: the raw name
// would never equal its record, and the machine envelope refuses it.
func gitSnapshot(root string) LocalGitSnapshot {
	branch := gitNullable(root, "symbolic-ref", "--quiet", "HEAD")
	if branch != nil {
		*branch = string([]rune(strings.TrimPrefix(*branch, "refs/heads/")))
	}
	return LocalGitSnapshot{Branch: branch, Head: gitNullable(root, "rev-parse", "--verify", "HEAD")}
}

func (s *Service) validateLocalMarker(data []byte) error {
	marker, err := decodeLayoutMarkerStrict(data)
	if err != nil {
		return WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("decode local layout marker: %w", err))
	}
	if marker.StorageMode != StorageLocal || marker.SpecsDir != s.paths.LogicalSpecsDir || marker.PlanningDir != s.paths.LogicalPlanningDir {
		return WithMachineErrorCode(MachineCodeUnsupported, fmt.Errorf("local inspection no longer matches the active storage context"))
	}
	return nil
}

func decodeLocalOrigin(data []byte) (localOrigin, error) {
	if err := checkDocumentFraming(data); err != nil {
		return localOrigin{}, err
	}
	var origin localOrigin
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&origin); err != nil {
		return localOrigin{}, err
	}
	if origin.SchemaVersion != 1 || origin.WorktreeRoot == "" || origin.GitCommonDir == "" || origin.InitializedAt == "" {
		return localOrigin{}, fmt.Errorf("origin must contain the schema-1 local origin fields")
	}
	if _, err := time.Parse(time.RFC3339, origin.InitializedAt); err != nil {
		return localOrigin{}, fmt.Errorf("invalid initialized_at: %w", err)
	}
	return origin, nil
}

func (s *Service) localExclusions(exclude string) ([]LocalExclusion, []LocalViolation, error) {
	managed := []string{markerRelPath(), localStorageRoot + "/"}
	installed, err := s.InstalledSkillVersions()
	if err != nil {
		return nil, nil, WithMachineErrorCode(MachineCodeRepositoryInvalid, fmt.Errorf("inspect installed local skills: %w", err))
	}
	for _, skill := range installed {
		if skill.Version != "" || skill.MatchesPackage {
			dir := filepath.ToSlash(filepath.Dir(skill.Path))
			tracked, err := skillAdoptedByGit(s.paths.WorktreeRoot, dir)
			if err != nil {
				return nil, nil, err
			}
			// A copy tracked by Git belongs to the adopter, and a tracked path
			// can never be effectively excluded, so requiring it would be an
			// unsatisfiable violation.
			if !tracked {
				managed = append(managed, dir)
			}
		}
	}
	slices.Sort(managed)
	managed = slices.Compact(managed)
	exclusions := make([]LocalExclusion, 0, len(managed)+4)
	violations := []LocalViolation{}
	block, external := splitLocalExclusions(exclude)
	for _, item := range managed {
		effective := gitIgnored(s.paths.WorktreeRoot, item)
		exclusions = append(exclusions, LocalExclusion{Path: item, Source: "managed", Effective: effective})
		if !block[item] || !effective {
			path := item
			violations = append(violations, LocalViolation{Code: "local_exclusion_invalid", Message: "managed local path is not effectively excluded", Path: &path})
		}
	}
	for _, item := range external {
		exclusions = append(exclusions, LocalExclusion{Path: item, Source: "external", Effective: gitIgnored(s.paths.WorktreeRoot, item)})
	}
	slices.SortFunc(exclusions, func(a, b LocalExclusion) int { return strings.Compare(a.Path, b.Path) })
	return exclusions, violations, nil
}

func splitLocalExclusions(exclude string) (map[string]bool, []string) {
	managed := map[string]bool{}
	external := []string{}
	inManagedBlock := false
	for _, line := range strings.Split(exclude, "\n") {
		line = strings.TrimSpace(line)
		switch line {
		case localExcludeBegin:
			inManagedBlock = true
			continue
		case localExcludeEnd:
			inManagedBlock = false
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if inManagedBlock {
			managed[line] = true
			continue
		}
		external = append(external, line)
	}
	return managed, external
}

func gitIgnored(root, path string) bool {
	_, err := gitCommand(root, "check-ignore", "-q", "--no-index", path)
	return err == nil
}

func sameLocalInspection(a, b localInspectionSnapshot) bool {
	return bytes.Equal(a.marker, b.marker) && bytes.Equal(a.origin, b.origin) && bytes.Equal(a.exclude, b.exclude) &&
		sameGitSnapshot(a.current, b.current)
}

func sameGitSnapshot(a, b LocalGitSnapshot) bool {
	return nullableEqual(a.Branch, b.Branch) && nullableEqual(a.Head, b.Head)
}

func nullableEqual(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func (s *Service) localDrift(origin localOrigin, current LocalGitSnapshot) string {
	if current.Head == nil {
		return "unborn"
	}
	if origin.Head == nil {
		return "unavailable"
	}
	if *origin.Head == *current.Head && nullableEqual(origin.Branch, current.Branch) {
		return "same"
	}
	if !nullableEqual(origin.Branch, current.Branch) {
		return "branch_changed"
	}
	if _, err := gitCommand(s.paths.WorktreeRoot, "merge-base", "--is-ancestor", *origin.Head, *current.Head); err == nil {
		return "descendant"
	}
	return "diverged"
}

// historyLacksCommit reports whether Git knows that the history of head does not
// contain commit. A commit that this clone does not have counts as not contained;
// any other failure of Git is no answer.
func historyLacksCommit(root, commit, head string) bool {
	ask := func(args ...string) int {
		command := exec.Command("git", append([]string{"-C", root}, args...)...)
		// A partial clone would ask its remote for a missing commit on every command.
		// Git before 2.45 knows only the second variable.
		command.Env = append(readOnlyGitEnvironment(), "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=none")
		_ = command.Run()
		return command.ProcessState.ExitCode()
	}
	switch ask("merge-base", "--is-ancestor", commit, head) {
	case 0:
		return false
	case 1:
		return true
	}
	// merge-base fails alike for a missing commit and for a damaged one; cat-file
	// exits with 1 only when it finds no such object.
	return ask("cat-file", "-e", commit) == 1
}

// LocalHeadDriftWarnings reports that the current history does not contain the
// commit an initialized local plan was made at. LocalStatus classifies every drift;
// a warning after each ordinary commit would only teach users to ignore it (T-537).
// Committed storage, and a plan made before the first commit, need no Git call.
func (s *Service) LocalHeadDriftWarnings() ([]Warning, error) {
	if s.paths.Storage.Mode != StorageLocal {
		return nil, nil
	}
	record, _, err := s.readLocalOrigin()
	if err != nil || record.Head == nil {
		return nil, err
	}
	// The guard of LocalStatus: Git must answer, and an exported GIT_DIR must not
	// name another repository, whose objects say nothing about this history.
	if _, err := localExcludePath(s.paths); err != nil {
		return nil, err
	}
	origin := LocalGitSnapshot{Branch: record.Branch, Head: record.Head}
	current := gitSnapshot(s.paths.WorktreeRoot)
	if nullableEqual(origin.Head, current.Head) {
		return nil, nil
	}
	if current.Head != nil && !historyLacksCommit(s.paths.WorktreeRoot, *origin.Head, *current.Head) {
		return nil, nil
	}
	return []Warning{{
		Code: "local_head_drift",
		Message: fmt.Sprintf("warning: this local plan was made at %s, but the worktree is now at %s, whose history does not contain that commit; the plan may describe other source history (see taskrail local status)",
			describeGitSnapshot(origin), describeGitSnapshot(current)),
		Origin:  origin,
		Current: current,
	}}, nil
}

// describeGitSnapshot quotes both values: the message goes to a terminal, and the
// origin record is a file that anything can have edited.
func describeGitSnapshot(snapshot LocalGitSnapshot) string {
	place, commit := "a detached HEAD", "no commit"
	if snapshot.Branch != nil {
		place = fmt.Sprintf("branch %q", *snapshot.Branch)
	}
	if snapshot.Head != nil {
		commit = fmt.Sprintf("commit %.12q", *snapshot.Head)
	}
	return place + " with " + commit
}
