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
)

const localInitCommand = "init"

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
	if steps := s.savedPlanSteps(); steps != "" {
		return InitResult{}, WithMachineErrorCode(MachineCodeNotInitialized, errors.New(steps))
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
		return InitResult{}, explainMixedState(WithMachineErrorCode(MachineCodePathBlocked, err), true)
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
	created := s.missingLocalInitDirectories(observed)
	defer func() {
		if err != nil {
			s.removeUnusedLocalInitDirectories(created)
		}
	}()
	// durabletx requires an existing managed root. The next local init accepts these
	// empty directories if the process dies before the transaction is prepared.
	if err := os.MkdirAll(s.paths.TasksDir, 0o755); err != nil {
		return InitResult{}, fmt.Errorf("create local tasks directory: %w", err)
	}
	members, markerBytes, err := s.initLocalMembers()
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
	exclusion, consumed := observed.exclude.transaction(s.paths.GitCommonDir)
	if _, err := durabletx.Run(context.Background(), lock, s.paths.LockRepository(), durabletx.Request{
		Command:                  localInitCommand,
		Consumed:                 consumed,
		Members:                  append(exclusion, members...),
		Validate:                 validate,
		ValidateBeforeCandidates: validateBeforeCandidates,
	}); err != nil {
		return InitResult{}, s.mapMigrationFailure(transactionID, err)
	}
	return s.initLocalResult(in, observed.skillPlan, markerBytes, installed)
}

// initLocalObservation is one read of the mutable inputs local init publishes
// against: the effective Git exclusion, its candidate content, and the skill
// plan when skills are requested.
type initLocalObservation struct {
	exclude   localExcludePlan
	skillPlan localSkillPlan
}

// initLocalObserve reads the local-init inputs and rejects unsafe ones.
// underLock selects the stricter pass that runs under the writer lock and also
// checks the storage root.
func (s *Service) initLocalObserve(in InitInput, underLock bool) (initLocalObservation, error) {
	exclude, err := s.planLocalExclude()
	if err != nil {
		return initLocalObservation{}, err
	}
	if err := s.preflightLocalPaths(underLock); err != nil {
		return initLocalObservation{}, err
	}
	observed := initLocalObservation{exclude: exclude}
	if !in.WithSkills {
		return observed, s.refuseHiddenFiles(observed.exclude)
	}
	observed.skillPlan, err = s.planLocalSkills()
	if err != nil {
		return initLocalObservation{}, err
	}
	if err := validateFreshLocalSkillPlan(observed.skillPlan, localSkillCreate, ""); err != nil {
		return initLocalObservation{}, err
	}
	observed.exclude.candidate, err = localSkillExclusionCandidate(exclude.candidate, observed.skillPlan)
	if err != nil {
		return initLocalObservation{}, err
	}
	if err := s.refuseHiddenFiles(observed.exclude); err != nil {
		return initLocalObservation{}, err
	}
	if underLock && testHookLocalSkillsPlanned != nil {
		if err := testHookLocalSkillsPlanned(); err != nil {
			return initLocalObservation{}, err
		}
	}
	return observed, nil
}

// initLocalMembers builds the marker, origin, and layout members of the
// local-init transaction, returning the marker bytes the result digests.
func (s *Service) initLocalMembers() ([]durabletx.Member, []byte, error) {
	markerBytes, err := localMarkerBytes()
	if err != nil {
		return nil, nil, err
	}
	origin, err := localOriginBytes(s.paths, s.now)
	if err != nil {
		return nil, nil, err
	}
	members := []durabletx.Member{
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
	expected := map[string]string{string(durabletx.Git) + "\x00" + filepath.ToSlash(observed.exclude.path): digestBytes(observed.exclude.original)}
	for _, member := range members {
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
		// Before the exclusion lands there is nothing to prove yet; the pass between it
		// and the plan files proves it before their first byte.
		if slices.ContainsFunc(evidence, func(item durabletx.Evidence) bool {
			return item.Kind == durabletx.Git && item.CandidateSHA256 != "" && item.CurrentSHA256 != item.CandidateSHA256
		}) {
			return nil
		}
		return s.verifyLocalIgnored()
	}
	validateBeforeCandidates = func([]durabletx.Evidence) error {
		if in.WithSkills {
			plan, err := s.planLocalSkills()
			if err != nil {
				return err
			}
			if err := validateFreshLocalSkillPlan(plan, localSkillCreate, localSkillExclusionManaged); err != nil {
				return err
			}
		}
		return s.verifyLocalIgnored()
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
	var lines strings.Builder
	for _, exclusion := range plan.Exclusions {
		switch {
		case exclusion.Ownership == localSkillExclusionCreate:
			lines.WriteString(exclusion.Path + "\n")
		case exclusion.Ownership == localSkillExclusionManaged && exclusion.Effective:
			// Left by deleted skills, or shared with another worktree.
		default:
			return nil, fmt.Errorf("local skill exclusion %s is not safe to create", exclusion.Path)
		}
	}
	return []byte(strings.Replace(string(exclude), localExcludeEnd, lines.String()+localExcludeEnd, 1)), nil
}

func validateFreshLocalSkillPlan(plan localSkillPlan, destinationAction, exclusionOwnership string) error {
	if len(plan.Unexpected) != 0 {
		return unexpectedSkillError(plan.Unexpected[0].Path)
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
		action := writeActionCreate
		if exclusion.Ownership == localSkillExclusionManaged {
			action = writeActionPreserve
		}
		report = append(report, InitSkillExclusion{Path: exclusion.Path, Action: action})
	}
	return report
}

// missingLocalInitDirectories lists the directories that local init is about to create,
// children first, so that a failure never removes one that was there before.
func (s *Service) missingLocalInitDirectories(observed initLocalObservation) []string {
	wanted := []string{s.paths.TasksDir, s.paths.SpecsDir, s.paths.RuntimeDir, filepath.Dir(observed.exclude.path)}
	for _, destination := range observed.skillPlan.Destinations {
		wanted = append(wanted, filepath.Dir(filepath.Join(s.paths.RepoRoot, filepath.FromSlash(destination.Path))))
	}
	var missing []string
	for _, dir := range wanted {
		for ; !exists(dir) && !slices.Contains(missing, dir); dir = filepath.Dir(dir) {
			missing = append(missing, dir)
		}
	}
	slices.SortFunc(missing, func(a, b string) int { return len(b) - len(a) })
	return missing
}

// removeUnusedLocalInitDirectories leaves a published plan and a retained transaction
// alone: recovery recognizes the directories of a transaction by their identity (T-585).
func (s *Service) removeUnusedLocalInitDirectories(created []string) {
	if _, err := inspectRecovery(s.paths); err != nil || exists(s.paths.ConfigFile) {
		return
	}
	for _, directory := range created {
		// Another program can have put a file or a link there, which os.Remove would delete.
		if info, err := os.Lstat(directory); err == nil && info.IsDir() {
			_ = os.Remove(directory) // Fails for a directory that is not empty.
		}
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
	info := filepath.Dir(value)
	// An exported GIT_DIR can reach the shared directory through a symlink.
	value = filepath.Join(physicalPath(filepath.Dir(info)), filepath.Base(info), filepath.Base(value))
	rel, err := filepath.Rel(paths.GitCommonDir, value)
	if err != nil || rel != filepath.Join("info", "exclude") {
		// An exported GIT_DIR can name a submodule, whose directory is inside this one.
		return "", WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("effective Git exclusion %s is not the one of the shared Git directory", value))
	}
	return value, nil
}

func gitRelativePath(root, target string) string {
	rel, _ := filepath.Rel(root, target)
	return filepath.ToSlash(rel)
}

func (s *Service) preflightLocalPaths(checkStorageRoot bool) error {
	if checkStorageRoot && exists(s.paths.StorageRoot) &&
		!isEmptyLocalInitScaffold(s.paths.StorageRoot, s.paths.LogicalSpecsDir, s.paths.LogicalPlanningDir) {
		return WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("local storage root %s already exists", localStorageRoot))
	}
	for _, path := range []string{localStorageRoot, markerRelPath()} {
		if output, err := worktreeGit(s.paths.WorktreeRoot, "ls-files", "--error-unmatch", "--", path).Output(); err == nil && len(output) != 0 {
			return WithMachineErrorCode(MachineCodePathBlocked, fmt.Errorf("Git tracks local destination %s", path))
		}
		if staged, err := gitStaged(s.paths.WorktreeRoot, path); err != nil {
			return err
		} else if staged {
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
		return fmt.Errorf("Git exclusion is missing the Taskrail local-storage entry")
	}
	for _, path := range []string{
		markerRelPath(),
		filepath.ToSlash(relPath(s.paths.RepoRoot, s.paths.PlanningDir)),
		filepath.ToSlash(relPath(s.paths.RepoRoot, s.paths.RuntimeDir)),
	} {
		if err := worktreeGit(s.paths.WorktreeRoot, "check-ignore", "-q", "--no-index", path).Run(); err != nil {
			return fmt.Errorf("local destination %s is not effectively ignored", path)
		}
		if output, err := worktreeGit(s.paths.WorktreeRoot, "ls-files", "--error-unmatch", "--", path).Output(); err == nil && len(output) != 0 {
			return fmt.Errorf("local destination %s is tracked", path)
		}
		if err := worktreeGit(s.paths.WorktreeRoot, "diff", "--cached", "--quiet", "--", path).Run(); err != nil {
			return fmt.Errorf("local destination %s is staged", path)
		}
	}
	return nil
}

func localOriginBytes(paths Paths, now func() time.Time) ([]byte, error) {
	current := gitSnapshot(paths.WorktreeRoot)
	return json.Marshal(localOrigin{SchemaVersion: 1, WorktreeRoot: paths.WorktreeRoot, GitCommonDir: paths.GitCommonDir, Branch: current.Branch, Head: current.Head, InitializedAt: now().UTC().Format(time.RFC3339)})
}

func gitNullable(root string, args ...string) *string {
	output, err := worktreeGit(root, args...).Output()
	value := strings.TrimSpace(string(output))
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
