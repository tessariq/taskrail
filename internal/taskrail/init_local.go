package taskrail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/tessariq/taskrail/internal/durabletx"
	"github.com/tessariq/taskrail/internal/repolock"
	"gopkg.in/yaml.v3"
)

const localInitCommand = "init"

const localExcludeBegin = "# taskrail local planning begin"
const localExcludeEnd = "# taskrail local planning end"

var testHookLocalTransactionReady func() error
var testHookLocalSkillsPlanned func() error

type localOrigin struct {
	SchemaVersion int     `json:"schema_version"`
	WorktreeRoot  string  `json:"worktree_root"`
	GitCommonDir  string  `json:"git_common_dir"`
	Branch        *string `json:"branch"`
	Head          *string `json:"head"`
	InitializedAt string  `json:"initialized_at"`
}

// initLocal is intentionally a fresh-layout operation. A repository that has
// already chosen a marker must use its discovered mode rather than converting
// committed planning in place.
func (s *Service) initLocal(in InitInput) (InitResult, error) {
	if err := rejectUpgradeOnlyInputs(in); err != nil {
		return InitResult{}, err
	}
	if in.ForceSkills {
		return InitResult{}, invalidArgumentsf("init --local --with-skills creates only absent skills; run init --with-skills --force after local initialization")
	}
	if _, found, err := readMarker(s.paths.RepoRoot); err != nil {
		return InitResult{}, err
	} else if found {
		return InitResult{}, WithMachineErrorCode(MachineCodeDestinationExists,
			fmt.Errorf("repository already has %s", markerRelPath()))
	}
	git, err := discoverGitWorktree(s.paths.RepoRoot)
	if err != nil {
		return InitResult{}, err
	}
	if git.WorktreeRoot == "" {
		return InitResult{}, WithMachineErrorCode(MachineCodeUnsupported, fmt.Errorf("init --local requires a Git worktree"))
	}
	paths := pathsFromDiscovery(s.paths.RepoRoot, defaultLayoutConfig(), localStorage(), git)
	if err := validateDiscoveredPaths(paths); err != nil {
		return InitResult{}, WithMachineErrorCode(MachineCodePathBlocked, err)
	}
	local := *s
	local.paths = paths
	return local.applyLocalInit(in)
}

func (s *Service) applyLocalInit(in InitInput) (result InitResult, err error) {
	// The pre-lock pass rejects obvious unsafe repositories before lock work;
	// only the observation rebuilt under the lock below is trusted.
	if _, err := s.initLocalObserve(in, false); err != nil {
		return InitResult{}, err
	}
	transactionID, err := newMigrationTransactionID()
	if err != nil {
		return InitResult{}, err
	}
	lock, err := acquireMutationLock(context.Background(), repolock.Request{
		Repository: s.paths.LockRepository(), Command: localInitCommand, TransactionID: transactionID,
		Capability: repolock.Capability{Commands: []string{localInitCommand}},
	})
	if err != nil {
		return InitResult{}, migrationLockError(err)
	}
	defer func() {
		if releaseErr := lock.Release(); releaseErr != nil && err == nil {
			err = releaseErr
		}
	}()
	// Rebuild the mutable Git and filesystem observations under the writer lock.
	// This pass is the candidate that publication is allowed to trust.
	observed, err := s.initLocalObserve(in, true)
	if err != nil {
		return InitResult{}, err
	}
	// durabletx requires an existing managed root. These empty directories are
	// removed on handled failure and safely discarded by the next local init if a
	// process dies before the transaction journal is prepared.
	if err := os.MkdirAll(s.paths.StorageRoot, 0o755); err != nil {
		return InitResult{}, fmt.Errorf("create local storage root: %w", err)
	}
	committed := false
	defer func() {
		if !committed && err != nil {
			s.cleanupEmptyLocalInitDirectories()
		}
	}()
	if err := os.MkdirAll(s.paths.TasksDir, 0o755); err != nil {
		return InitResult{}, fmt.Errorf("create local tasks directory: %w", err)
	}
	members, markerBytes, err := s.initLocalMembers(observed)
	if err != nil {
		return InitResult{}, err
	}
	installed := SkillInstallResult{}
	if in.WithSkills {
		var skillMembers []durabletx.Member
		skillMembers, installed, err = initLocalSkillMembers(observed.skillPlan, in.SkillVersion)
		if err != nil {
			return InitResult{}, err
		}
		members = append(members, skillMembers...)
	}
	if testHookLocalTransactionReady != nil {
		if err := testHookLocalTransactionReady(); err != nil {
			return InitResult{}, err
		}
	}
	validate, validateBeforeCandidates := s.initLocalValidators(in, observed, members)
	if _, err := durabletx.Run(context.Background(), lock, s.paths.LockRepository(), durabletx.Request{
		Command:                  localInitCommand,
		Members:                  members,
		Validate:                 validate,
		ValidateBeforeCandidates: validateBeforeCandidates,
	}); err != nil {
		return InitResult{}, s.mapMigrationFailure(transactionID, err)
	}
	committed = true
	return s.initLocalResult(in, observed.skillPlan, markerBytes, installed)
}

// initLocalObservation is one read of the mutable inputs local init publishes
// against: the effective Git exclusion, its candidate content, and the skill
// plan when skills are requested.
type initLocalObservation struct {
	excludePath     string
	excludeOriginal []byte
	exclude         []byte
	skillPlan       localSkillPlan
}

// initLocalObserve reads the local-init inputs and rejects unsafe ones.
// underLock selects the stricter pass that runs under the writer lock: it
// first discards empty directories a crashed run left behind, then also
// checks the storage root and destinations.
func (s *Service) initLocalObserve(in InitInput, underLock bool) (initLocalObservation, error) {
	excludePath, err := localExcludePath(s.paths)
	if err != nil {
		return initLocalObservation{}, err
	}
	excludeOriginal, err := readInitFile(excludePath)
	if err != nil {
		return initLocalObservation{}, fmt.Errorf("inspect Git exclusion: %w", err)
	}
	exclude, err := localExcludeCandidate(excludeOriginal)
	if err != nil {
		return initLocalObservation{}, err
	}
	if underLock {
		s.recoverEmptyLocalInitDirectories()
	}
	if err := s.preflightLocalPaths(underLock); err != nil {
		return initLocalObservation{}, err
	}
	observed := initLocalObservation{excludePath: excludePath, excludeOriginal: excludeOriginal, exclude: exclude}
	if !in.WithSkills {
		return observed, nil
	}
	observed.skillPlan, err = s.planLocalSkills()
	if err != nil {
		return initLocalObservation{}, err
	}
	if err := validateFreshLocalSkillPlan(observed.skillPlan, localSkillCreate, localSkillExclusionCreate); err != nil {
		return initLocalObservation{}, err
	}
	observed.exclude, err = localSkillExclusionCandidate(observed.exclude, observed.skillPlan)
	if err != nil {
		return initLocalObservation{}, err
	}
	if underLock && testHookLocalSkillsPlanned != nil {
		if err := testHookLocalSkillsPlanned(); err != nil {
			return initLocalObservation{}, err
		}
	}
	return observed, nil
}

// initLocalMembers builds the exclusion, marker, origin, and layout members of
// the local-init transaction, returning the marker bytes the result digests.
func (s *Service) initLocalMembers(observed initLocalObservation) ([]durabletx.Member, []byte, error) {
	marker := Layout2Config{
		LayoutVersion: layout2Version, SpecsDir: defaultSpecsDir, PlanningDir: defaultPlanningDir,
		StorageMode: StorageLocal, ImplementationReviewMaxRounds: defaultImplementationReviewMaxRounds,
	}
	markerBytes, err := yaml.Marshal(marker)
	if err != nil {
		return nil, nil, err
	}
	origin, err := localOriginBytes(s.paths, s.now)
	if err != nil {
		return nil, nil, err
	}
	excludePath := observed.excludePath
	members := []durabletx.Member{
		{Kind: durabletx.Git, Reported: filepath.ToSlash(excludePath), Path: gitRelativePath(s.paths.GitCommonDir, excludePath), Content: observed.exclude, PreSemantic: true},
		{Kind: durabletx.Worktree, Reported: markerRelPath(), Path: markerRelPath(), Content: markerBytes},
		{Kind: durabletx.Worktree, Reported: filepath.ToSlash(relPath(s.paths.RepoRoot, filepath.Join(s.paths.RuntimeDir, "origin.json"))), Path: filepath.ToSlash(relPath(s.paths.RepoRoot, filepath.Join(s.paths.RuntimeDir, "origin.json"))), Content: origin},
	}
	for _, file := range s.layoutFiles() {
		var content []byte
		switch {
		case file.starter != nil:
			content = []byte(file.starter())
		case file.kind == writeKindNote:
			content = []byte(starterNotes())
		case file.kind == writeKindState:
			// Local init publishes a layout-2 marker, so its fresh state is schema 2.
			schema := stateSchemaForLayout(layout2Version)
			state := starterState(s.now(), schema)
			content, err = marshalStateAtSchema(schema, state)
			if err != nil {
				return nil, nil, err
			}
		}
		members = append(members, durabletx.Member{Kind: durabletx.Managed, Reported: file.logical, Path: file.logical, Content: content})
	}
	return members, markerBytes, nil
}

// initLocalSkillMembers stamps each planned embedded skill into a transaction
// member.
func initLocalSkillMembers(plan localSkillPlan, version string) ([]durabletx.Member, SkillInstallResult, error) {
	var members []durabletx.Member
	installed := SkillInstallResult{}
	for _, destination := range plan.Destinations {
		stamped, err := localSkillStampPackaged(destination.PackagePath, version)
		if err != nil {
			return nil, SkillInstallResult{}, err
		}
		members = append(members, durabletx.Member{Kind: durabletx.Worktree, Reported: destination.Path, Path: destination.Path, Content: stamped})
		installed.Written = append(installed.Written, destination.Path)
	}
	return members, installed, nil
}

// initLocalValidators returns the durabletx validation hooks: the exclusion
// must still hold its observed bytes and every other member must still be
// absent, and requested skills must still plan cleanly.
func (s *Service) initLocalValidators(in InitInput, observed initLocalObservation, members []durabletx.Member) (validate, validateBeforeCandidates func([]durabletx.Evidence) error) {
	expected := map[string]string{string(durabletx.Git) + "\x00" + filepath.ToSlash(observed.excludePath): digestBytes(observed.excludeOriginal)}
	for _, member := range members[1:] {
		expected[string(member.Kind)+"\x00"+member.Reported] = ""
	}
	validate = func(evidence []durabletx.Evidence) error {
		for _, item := range evidence {
			if want, ok := expected[string(item.Kind)+"\x00"+item.Reported]; ok && item.OriginalSHA256 != want {
				return fmt.Errorf("%s changed after local-init preflight", item.Reported)
			}
		}
		if in.WithSkills {
			if err := s.initLocalRevalidateSkills(evidence); err != nil {
				return err
			}
		}
		return s.verifyLocalIgnored()
	}
	if !in.WithSkills {
		return validate, validate
	}
	validateBeforeCandidates = func(evidence []durabletx.Evidence) error {
		plan, planErr := s.planLocalSkills()
		if planErr != nil {
			return planErr
		}
		return validateFreshLocalSkillPlan(plan, localSkillCreate, localSkillExclusionManaged)
	}
	return validate, validateBeforeCandidates
}

// initLocalRevalidateSkills re-plans the skills against the evidence: once the
// skill candidates are published they must read as managed refreshes, before
// that as fresh creates.
func (s *Service) initLocalRevalidateSkills(evidence []durabletx.Evidence) error {
	plan, err := s.planLocalSkills()
	if err != nil {
		return err
	}
	if localSkillCandidatesPublished(evidence) {
		return validateFreshLocalSkillPlan(plan, localSkillRefresh, localSkillExclusionManaged)
	}
	return validateFreshLocalSkillPlan(plan, localSkillCreate, "")
}

// initLocalResult reports a committed local init.
func (s *Service) initLocalResult(in InitInput, skillPlan localSkillPlan, markerBytes []byte, installed SkillInstallResult) (InitResult, error) {
	digest, err := markerDigestBytes(markerBytes)
	if err != nil {
		return InitResult{}, err
	}
	result := InitResult{
		Outcome: InitCreated, ToVersion: layout2Version, Applied: true, StorageMode: string(StorageLocal),
		Config: InitConfig{Path: markerRelPath(), Action: configActionCreate, CandidateSHA256: digest}, SkillInstall: installed,
		Writes: s.localInitWrites(), Notes: s.initNotes(true, false, nil), Skills: []InitSkill{}, SkillExclusions: []InitSkillExclusion{}, ContinuationNotes: []string{},
		Validation: &ValidationResult{Valid: true, Violations: Violations{}},
	}
	if !in.WithSkills {
		return result, nil
	}
	result.Skills, _, err = s.skillReport(installed)
	if err != nil {
		return InitResult{}, err
	}
	result.SkillExclusions = localSkillExclusionReport(skillPlan)
	return result, nil
}

func localSkillExclusionCandidate(exclude []byte, plan localSkillPlan) ([]byte, error) {
	for _, exclusion := range plan.Exclusions {
		if exclusion.Ownership != localSkillExclusionCreate {
			return nil, fmt.Errorf("local skill exclusion %s is not safe to create", exclusion.Path)
		}
	}
	paths := make([]string, 0, len(plan.Exclusions))
	for _, exclusion := range plan.Exclusions {
		paths = append(paths, exclusion.Path)
	}
	return []byte(strings.Replace(string(exclude), localExcludeEnd, strings.Join(paths, "\n")+"\n"+localExcludeEnd, 1)), nil
}

func validateFreshLocalSkillPlan(plan localSkillPlan, destinationAction, exclusionOwnership string) error {
	if len(plan.Unexpected) != 0 {
		return fmt.Errorf("local skill destination %s contains adopter-owned content", plan.Unexpected[0].Path)
	}
	for _, destination := range plan.Destinations {
		if destination.Action != destinationAction {
			return fmt.Errorf("local skill destination %s is not safe to %s", destination.Path, destinationAction)
		}
	}
	for _, exclusion := range plan.Exclusions {
		if exclusionOwnership != "" && exclusion.Ownership != exclusionOwnership {
			return fmt.Errorf("local skill exclusion %s is not %s", exclusion.Path, exclusionOwnership)
		}
	}
	return nil
}

func localSkillCandidatesPublished(evidence []durabletx.Evidence) bool {
	for _, item := range evidence {
		if isSkillDestination(item.Reported) && item.CurrentSHA256 != item.CandidateSHA256 {
			return false
		}
	}
	return true
}

func localSkillExclusionReport(plan localSkillPlan) []InitSkillExclusion {
	report := make([]InitSkillExclusion, 0, len(plan.Exclusions))
	for _, exclusion := range plan.Exclusions {
		report = append(report, InitSkillExclusion{Path: exclusion.Path, Action: writeActionCreate})
	}
	return report
}

func (s *Service) recoverEmptyLocalInitDirectories() {
	s.cleanupEmptyLocalInitDirectories()
}

func (s *Service) cleanupEmptyLocalInitDirectories() {
	for _, directory := range []string{
		s.paths.TasksDir,
		s.paths.PlanningDir,
		s.paths.SpecsDir,
		s.paths.RuntimeDir,
		s.paths.StorageRoot,
		filepath.Join(s.paths.RepoRoot, taskrailConfigDir),
	} {
		_ = os.Remove(directory)
	}
}

func (s *Service) localInitWrites() []WriteEntry {
	writes := []WriteEntry{{Path: markerRelPath(), Kind: writeKindConfig, Action: writeActionCreate}}
	for _, file := range s.layoutFiles() {
		writes = append(writes, WriteEntry{Path: file.logical, Kind: file.kind, Action: writeActionCreate})
	}
	slices.SortFunc(writes, func(a, b WriteEntry) int { return strings.Compare(a.Path, b.Path) })
	return writes
}

func markerDigestBytes(data []byte) (string, error) {
	if _, err := decodeLayoutMarkerStrict(data); err != nil {
		return "", err
	}
	return digestBytes(data), nil
}

func localExcludePath(paths Paths) (string, error) {
	output, err := gitCommand(paths.WorktreeRoot, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return "", err
	}
	value := strings.TrimSpace(output)
	if value == "" {
		return "", fmt.Errorf("Git returned an empty exclusion path")
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(paths.WorktreeRoot, value)
	}
	value = filepath.Clean(value)
	rel, err := filepath.Rel(paths.GitCommonDir, value)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("effective Git exclusion %s is outside the shared Git directory", value))
	}
	return value, nil
}

func gitRelativePath(root, target string) string {
	rel, _ := filepath.Rel(root, target)
	return filepath.ToSlash(rel)
}

func localExcludeCandidate(original []byte) ([]byte, error) {
	text := strings.TrimSuffix(string(original), "\n")
	if strings.Contains(text, localExcludeBegin) || strings.Contains(text, localExcludeEnd) || strings.Contains(text, ".taskrail/local") {
		return nil, WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("Git exclusion already contains a Taskrail local-storage entry"))
	}
	if text != "" {
		text += "\n"
	}
	return []byte(text + localExcludeBegin + "\n.taskrail/config.yml\n.taskrail/local/\n" + localExcludeEnd + "\n"), nil
}

func (s *Service) preflightLocalPaths(checkStorageRoot bool) error {
	if checkStorageRoot {
		if entries, err := os.ReadDir(s.paths.StorageRoot); err == nil {
			if len(entries) != 0 {
				return WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("local storage root %s already exists", localStorageRoot))
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if checkStorageRoot {
		for _, physical := range []string{s.paths.SpecsDir, s.paths.PlanningDir, filepath.Join(s.paths.RuntimeDir, "origin.json")} {
			if _, err := os.Lstat(physical); !os.IsNotExist(err) {
				if err == nil {
					return WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("local destination %s already exists", relPath(s.paths.RepoRoot, physical)))
				}
				return err
			}
		}
	}
	for _, path := range []string{localStorageRoot, markerRelPath()} {
		if output, err := gitCommand(s.paths.WorktreeRoot, "ls-files", "--error-unmatch", "--", path); err == nil && strings.TrimSpace(output) != "" {
			return WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("Git tracks local destination %s", path))
		}
		if _, err := gitCommand(s.paths.WorktreeRoot, "diff", "--cached", "--quiet", "--", path); err != nil {
			return WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("Git index contains local destination %s", path))
		}
	}
	return nil
}

func (s *Service) verifyLocalIgnored() error {
	excludePath, err := localExcludePath(s.paths)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(excludePath)
	if err != nil {
		return err
	}
	if !strings.Contains(string(data), localExcludeBegin) {
		if _, err := os.Lstat(s.paths.ConfigFile); errors.Is(err, os.ErrNotExist) {
			// Local initialization validates its unpublished candidate before the
			// exclusion member lands. A discovered local repository never has this
			// exemption: it must prove its managed paths are ignored.
			return nil
		}
		return fmt.Errorf("Git exclusion is missing the Taskrail local-storage entry")
	}
	for _, path := range []string{
		markerRelPath(),
		filepath.ToSlash(relPath(s.paths.RepoRoot, s.paths.PlanningDir)),
		filepath.ToSlash(relPath(s.paths.RepoRoot, s.paths.RuntimeDir)),
	} {
		if _, err := gitCommand(s.paths.WorktreeRoot, "check-ignore", "-q", "--no-index", path); err != nil {
			return fmt.Errorf("local destination %s is not effectively ignored", path)
		}
		if output, err := gitCommand(s.paths.WorktreeRoot, "ls-files", "--error-unmatch", "--", path); err == nil && strings.TrimSpace(output) != "" {
			return fmt.Errorf("local destination %s is tracked", path)
		}
		if _, err := gitCommand(s.paths.WorktreeRoot, "diff", "--cached", "--quiet", "--", path); err != nil {
			return fmt.Errorf("local destination %s is staged", path)
		}
	}
	return nil
}

func localOriginBytes(paths Paths, now func() time.Time) ([]byte, error) {
	branch := gitNullable(paths.WorktreeRoot, "symbolic-ref", "--quiet", "--short", "HEAD")
	head := gitNullable(paths.WorktreeRoot, "rev-parse", "--verify", "HEAD")
	return json.Marshal(localOrigin{SchemaVersion: 1, WorktreeRoot: paths.WorktreeRoot, GitCommonDir: paths.GitCommonDir, Branch: branch, Head: head, InitializedAt: now().UTC().Format(time.RFC3339)})
}

func gitNullable(root string, args ...string) *string {
	output, err := gitCommand(root, args...)
	value := strings.TrimSpace(output)
	if err != nil || value == "" {
		return nil
	}
	return &value
}

func gitCommand(root string, args ...string) (string, error) {
	command := exec.Command("git", append([]string{"-C", root}, args...)...)
	command.Env = readOnlyGitEnvironment()
	output, err := command.Output()
	if err != nil {
		return "", err
	}
	return string(output), nil
}

func readOnlyGitEnvironment() []string {
	values := make([]string, 0, len(os.Environ())+1)
	for _, entry := range os.Environ() {
		name, _, found := strings.Cut(entry, "=")
		if !found || !strings.EqualFold(name, "GIT_OPTIONAL_LOCKS") {
			values = append(values, entry)
		}
	}
	return append(values, "GIT_OPTIONAL_LOCKS=0")
}
