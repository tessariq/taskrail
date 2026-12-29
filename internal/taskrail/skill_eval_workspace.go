package taskrail

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// skillEvalSeedFile configures the harness and names the decoy, so an agent
// must not find it in the repository under evaluation (T-411).
const skillEvalSeedFile = "seed.json"

// skillEvalArmSource holds what one arm runs with, already checked against the
// digests the report records for that arm. It holds the bytes, so that editing
// the sources during a long run cannot stop it halfway.
type skillEvalArmSource struct {
	executable   []byte
	skills       map[string][]byte
	skillsSHA256 string
}

// loadSkillEvalArmSources checks both arms before the first adapter call,
// because a mismatch found later would waste the provider runs before it. A
// baseline that is adopted for every case needs no source.
func loadSkillEvalArmSources(input *SkillEvalRunInput) error {
	// Absolute, so that the environment filter recognizes the executables.
	for _, path := range []*string{&input.CandidateExecutablePath, &input.BaselineExecutablePath} {
		if *path == "" {
			continue
		}
		absolute, err := filepath.Abs(*path)
		if err != nil {
			return fmt.Errorf("resolve arm executable: %w", err)
		}
		*path = absolute
	}
	input.armSources = map[string]skillEvalArmSource{}
	for _, arm := range []struct {
		name, executablePath, executableSHA256, skillsRoot, skillsSHA256 string
		skillSHA256                                                      map[string]string
	}{
		{skillEvalCandidateArm, input.CandidateExecutablePath, input.CandidateExecutableSHA256, input.CandidateSkillsRoot, input.CandidateSkillsSHA256, input.CandidateSkillSHA256},
		{skillEvalBaselineArm, input.BaselineExecutablePath, input.BaselineExecutableSHA256, input.BaselineSkillsRoot, input.BaselineSkillsSHA256, input.BaselineSkillSHA256},
	} {
		var skills []string
		for _, item := range input.Registry {
			if arm.name == skillEvalCandidateArm || item.BaselineRequired && !slices.Contains(input.AdoptedBaselineCases, item.CaseID) {
				skills = append(skills, item.Skill)
			}
		}
		if len(skills) == 0 {
			continue
		}
		executable, err := os.ReadFile(arm.executablePath)
		if err != nil {
			return fmt.Errorf("read %s executable: %w", arm.name, err)
		}
		if skillEvalBytesDigest(executable) != arm.executableSHA256 {
			return fmt.Errorf("%s executable does not match its recorded digest", arm.name)
		}
		if err := checkSkillEvalDigest("taskrail-skill-set-v1", arm.skillsRoot, arm.skillsSHA256); err != nil {
			return fmt.Errorf("%s skills: %w", arm.name, err)
		}
		for _, skill := range skills {
			if err := checkSkillEvalDigest("taskrail-skill-v1", filepath.Join(arm.skillsRoot, skill), arm.skillSHA256[skill]); err != nil {
				return fmt.Errorf("%s skill %q: %w", arm.name, skill, err)
			}
		}
		contents, err := readSkillEvalPackage(arm.skillsRoot)
		if err != nil {
			return fmt.Errorf("read %s skills: %w", arm.name, err)
		}
		input.armSources[arm.name] = skillEvalArmSource{executable: executable, skills: contents, skillsSHA256: arm.skillsSHA256}
	}
	return nil
}

func readSkillEvalPackage(root string) (map[string][]byte, error) {
	files, contents := os.DirFS(root), map[string][]byte{}
	return contents, fs.WalkDir(files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if skillEvalGitInternals(entry) {
			return fs.SkipDir
		}
		if entry.IsDir() {
			return nil
		}
		contents[path], err = fs.ReadFile(files, path)
		return err
	})
}

func writeSkillEvalPackage(root string, contents map[string][]byte) error {
	for path, data := range contents {
		target := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func checkSkillEvalDigest(domain, root, want string) error {
	digest, err := skillEvalTreeDigest(domain, root)
	if err != nil {
		return err
	}
	if digest != want {
		return fmt.Errorf("content does not match its recorded digest")
	}
	return nil
}

// prepareSkillEvalArm fills one arm's workspace. The skills sit beside the
// repository because a tracked copy changes what the scenario observes: local
// mode, for example, cannot exclude a tracked path. The whole package is there
// because autonomous-recovery follows a sibling.
func prepareSkillEvalArm(workspace string, input SkillEvalRunInput, evaluation SkillEvalCase, arm string) (SkillEvalAdapterRequest, error) {
	source := input.armSources[arm]
	bin, repository, skills := filepath.Join(workspace, "bin"), filepath.Join(workspace, "repository"), filepath.Join(workspace, "skills")
	if err := seedSkillEvalRepository(evaluation, repository); err != nil {
		return SkillEvalAdapterRequest{}, err
	}
	if err := writeSkillEvalPackage(skills, source.skills); err != nil {
		return SkillEvalAdapterRequest{}, fmt.Errorf("copy skills: %w", err)
	}
	if err := checkSkillEvalDigest("taskrail-skill-set-v1", skills, source.skillsSHA256); err != nil {
		return SkillEvalAdapterRequest{}, fmt.Errorf("copied skills: %w", err)
	}
	name := "taskrail"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	executable := filepath.Join(bin, name)
	if err := os.Mkdir(bin, 0o700); err != nil {
		return SkillEvalAdapterRequest{}, err
	}
	if err := os.WriteFile(executable, source.executable, 0o700); err != nil {
		return SkillEvalAdapterRequest{}, fmt.Errorf("copy executable: %w", err)
	}
	env, err := skillEvalArmEnvironment(os.Environ(), bin, []string{input.CandidateExecutablePath, input.BaselineExecutablePath})
	if err != nil {
		return SkillEvalAdapterRequest{}, err
	}
	// The registry path leads back to case.json and seed.json.
	evaluation.fixtureRoot = ""
	// An adapter that puts Executable into a command must not change what the
	// other arm runs and what both are graded against.
	evaluation.Scenario.Setup = cloneSkillEvalActions(evaluation.Scenario.Setup)
	evaluation.Scenario.Actions = cloneSkillEvalActions(evaluation.Scenario.Actions)
	return SkillEvalAdapterRequest{Case: evaluation, Arm: arm, FixtureRoot: repository, SkillsRoot: skills, Executable: executable, Env: env}, nil
}

func cloneSkillEvalActions(actions []SkillEvalScenarioAction) []SkillEvalScenarioAction {
	cloned := slices.Clone(actions)
	for index := range cloned {
		cloned[index].Command = slices.Clone(cloned[index].Command)
	}
	return cloned
}

// seedSkillEvalRepository copies the declared fixture without the seed. The
// registry has already validated the seed, and the setup actions perform the
// initialization it records.
func seedSkillEvalRepository(evaluation SkillEvalCase, repository string) error {
	if evaluation.fixtureRoot == "" {
		return os.Mkdir(repository, 0o700)
	}
	if err := os.CopyFS(repository, os.DirFS(filepath.Join(evaluation.fixtureRoot, evaluation.Scenario.Fixture))); err != nil {
		return fmt.Errorf("copy fixture: %w", err)
	}
	if err := os.Remove(filepath.Join(repository, skillEvalSeedFile)); err != nil {
		return fmt.Errorf("withhold fixture seed: %w", err)
	}
	return nil
}

// skillEvalArmEnvironment makes bin the only place where a bare taskrail
// resolves. It drops every other PATH directory that has a taskrail or one of
// the source executables, and every variable that names one or that points Git
// or a shell at another directory: with GIT_DIR exported, setup would commit to
// the maintainer's repository (compare T-476). TASKRAIL stays unset, because the
// packaged skills then fall back to the bare name.
func skillEvalArmEnvironment(environ []string, bin string, sources []string) ([]string, error) {
	// An arm that needs no source has no path, and an empty one would match
	// every variable.
	sources = slices.DeleteFunc(sources, func(source string) bool { return source == "" })
	redirecting, err := gitRepositoryVariables()
	if err != nil {
		return nil, err
	}
	redirecting = append(redirecting, "PWD", "OLDPWD")
	var env, omitted []string
	directories := []string{bin}
	for _, entry := range environ {
		name, value, _ := strings.Cut(entry, "=")
		if runtime.GOOS == "windows" {
			name = strings.ToUpper(name)
		}
		switch {
		case name == "PATH":
			for _, directory := range filepath.SplitList(value) {
				switch {
				case !filepath.IsAbs(directory):
				case skillEvalDirectoryOffersTaskrail(directory, sources):
					omitted = append(omitted, directory)
				default:
					directories = append(directories, directory)
				}
			}
		case strings.HasPrefix(name, "TASKRAIL"), slices.Contains(redirecting, name):
		case slices.ContainsFunc(sources, func(source string) bool { return strings.Contains(value, source) }):
		default:
			env = append(env, entry)
		}
	}
	if !slices.ContainsFunc(directories, func(directory string) bool { return skillEvalDirectoryHas(directory, "git") }) {
		return nil, fmt.Errorf("no remaining PATH directory provides git; omitted because they hold another taskrail or a source executable: %s; unlink or move that binary", strings.Join(omitted, ", "))
	}
	return append(env, "PATH="+strings.Join(directories, string(os.PathListSeparator))), nil
}

func skillEvalDirectoryOffersTaskrail(directory string, sources []string) bool {
	// Git Bash also runs a file without extension, which LookPath does not find.
	if file, err := os.Stat(filepath.Join(directory, "taskrail")); err == nil && !file.IsDir() || skillEvalDirectoryHas(directory, "taskrail") {
		return true
	}
	info, err := os.Stat(directory)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(sources, func(source string) bool {
		sourceDirectory, err := os.Stat(filepath.Dir(source))
		return err == nil && os.SameFile(info, sourceDirectory)
	})
}

func skillEvalDirectoryHas(directory, name string) bool {
	_, err := exec.LookPath(filepath.Join(directory, name))
	return err == nil
}

// checkSkillEvalSeededPaths refuses an arm whose repository received harness
// files. Every registered setup ends in a commit of everything Git reports, so
// the path listings of the setup facts show what the adapter added. A skill copy
// is part of the scenario only after setup itself installed the skills.
func checkSkillEvalSeededPaths(evaluation SkillEvalCase, facts []SkillEvalObservedFact) error {
	listed, completed, installed := false, true, false
	for _, action := range evaluation.Scenario.Setup {
		index := slices.IndexFunc(facts, func(fact SkillEvalObservedFact) bool { return fact.Action == action.ID })
		if index < 0 {
			completed = false
			continue
		}
		fact := facts[index]
		completed = completed && fact.ExitCode == 0
		installed = installed || slices.Contains(action.Command, "--with-skills")
		listed = listed || fact.GitChangedPathsObserved && len(fact.GitChangedPaths) > 0
		for _, changed := range fact.GitChangedPaths {
			// Git's default listing, which hides the files below.
			if strings.HasSuffix(changed, "/") {
				return fmt.Errorf("setup action %q lists directory %q instead of its files; list paths with --untracked-files=all", action.ID, changed)
			}
			if changed == skillEvalSeedFile || !installed && skillEvalPackagedSkillPath(changed) {
				return fmt.Errorf("setup action %q lists harness file %q in the evaluated repository", action.ID, changed)
			}
		}
	}
	// A failed setup already grades fail and may have nothing to list.
	if completed && !listed {
		return fmt.Errorf("no setup fact lists the seeded paths, so the evaluated repository cannot be checked for harness files")
	}
	return nil
}

func skillEvalPackagedSkillPath(changed string) bool {
	return slices.ContainsFunc(shippableSkills, func(skill string) bool {
		return strings.Contains("/"+changed, "/skills/"+skill+"/")
	})
}

// createSkillEvalWorkspace returns a path without symlinks, as Taskrail reports it
// to the agent, because macOS links /tmp. It lies outside the raw tree, so the agent's
// own path leads neither to the evidence nor to the other arm (T-411).
func createSkillEvalWorkspace() (string, error) {
	workspace, err := os.MkdirTemp("", "skill-eval-")
	if err != nil {
		return "", err
	}
	absolute, err := filepath.Abs(workspace)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(absolute)
}

// removeSkillEvalExecutable retries, because Windows can keep a program that
// just exited locked for a moment, and a failure discards every finished arm.
func removeSkillEvalExecutable(executable string) error {
	var err error
	for range 20 {
		if err = os.RemoveAll(filepath.Dir(executable)); err == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return err
}

func runSkillEvalArm(ctx context.Context, input SkillEvalRunInput, evaluation SkillEvalCase, arm string) (*SkillEvalRun, error) {
	if err := skillEvalValidateExecutionAnchor(input); err != nil {
		return nil, fmt.Errorf("%s arm: %w", arm, err)
	}
	rawRoot := skillEvalRawRoot(input, evaluation, arm)
	if err := skillEvalConfinedRawRoot(input.ArtifactRoot, rawRoot); err != nil {
		return nil, fmt.Errorf("%s arm: %w", arm, err)
	}
	if err := os.MkdirAll(rawRoot, 0o700); err != nil {
		return nil, fmt.Errorf("create raw root: %w", err)
	}
	workspace, err := createSkillEvalWorkspace()
	if err != nil {
		return nil, fmt.Errorf("%s arm: create workspace: %w", arm, err)
	}
	defer os.RemoveAll(workspace)
	request, err := prepareSkillEvalArm(workspace, input, evaluation, arm)
	if err != nil {
		return nil, fmt.Errorf("%s arm: prepare workspace: %w", arm, err)
	}
	request.RawRoot = rawRoot
	observer := &skillEvalAgentObserver{repository: request.FixtureRoot}
	request.ObserveAgent = observer.observe
	// Kept until this run has a result, because a sealed stage may cover it.
	previousWrites, writesErr := readSkillEvalReceipt(rawRoot, skillEvalAgentWritesFile)
	previousRefs, refsErr := readSkillEvalReceipt(rawRoot, skillEvalAgentRefsFile)
	if err := errors.Join(writesErr, refsErr); err != nil {
		return nil, fmt.Errorf("%s arm: %w", arm, err)
	}
	result, err := input.Adapter.Run(ctx, request)
	// A stray process may keep the rest of the workspace from being deleted, but
	// a binary that stays behind would be reachable from the next arm.
	if removeErr := removeSkillEvalExecutable(request.Executable); removeErr != nil {
		return nil, fmt.Errorf("%s arm: remove executable: %w", arm, errors.Join(removeErr, err))
	}
	// The adapter ran between the pre-flight confinement check and every
	// downstream consumer of the raw root, so confinement is re-checked before
	// anything is recorded or accepted from it: an untrusted adapter that
	// replaced a raw-root ancestor during Run must not yield a runner-written
	// outcome receipt, grade, or digest read from the relocated namespace.
	// The component walk cannot see the artifact root or any ancestor above
	// it being replaced, because every component Lstat resolves through them,
	// so the pinned ancestor identities are re-verified too. This is post-run
	// detection — it cannot prevent or roll back bytes the adapter already
	// wrote after the swap; only a handle-bound write boundary could
	// establish that stronger prevention claim.
	if confErr := skillEvalConfinedRawRoot(input.ArtifactRoot, rawRoot); confErr != nil {
		return nil, fmt.Errorf("%s arm: raw root confinement changed during adapter run: %w", arm, confErr)
	}
	if confErr := skillEvalValidateExecutionAnchor(input); confErr != nil {
		return nil, fmt.Errorf("%s arm: raw root confinement changed during adapter run: %w", arm, confErr)
	}
	if err != nil {
		// Only a caller-declared unavailable arm is a reportable gap that leaves
		// the run incomplete. Any other adapter failure is a defect in this run
		// and must name itself rather than vanish into a lower arm count.
		if errors.Is(err, errSkillEvalArmUnavailable) {
			return nil, nil
		}
		return nil, fmt.Errorf("%s arm: %w", arm, err)
	}
	if !validSkillEvalRunOutcome(result.Outcome) {
		return nil, nil
	}
	// Before the outcome receipt, because adoption requires that receipt. One
	// left by an earlier run of the session would make the refused arm adoptable.
	err = checkSkillEvalSeededPaths(evaluation, result.Facts)
	if err == nil {
		err = writeSkillEvalReceipt(rawRoot, skillEvalAgentWritesFile, previousWrites, observer.writes(evaluation, result.Facts))
	}
	if err == nil {
		err = writeSkillEvalReceipt(rawRoot, skillEvalAgentRefsFile, previousRefs, observer.refs())
	}
	if err != nil {
		return nil, fmt.Errorf("%s arm: %w", arm, errors.Join(err, os.RemoveAll(filepath.Join(rawRoot, "outcome.json"))))
	}
	if err := writeSkillEvalOutcomeReceipt(rawRoot, result.Outcome); err != nil {
		return nil, fmt.Errorf("record declared outcome: %w", err)
	}
	grade, err := skillEvalDeterministicGrade(evaluation, rawRoot, result.Facts)
	if err != nil {
		return nil, fmt.Errorf("evaluate deterministic oracle: %w", err)
	}
	digest, err := nonEmptySkillEvalRawDigest(rawRoot)
	if err != nil {
		return nil, fmt.Errorf("validate raw evidence: %w", err)
	}
	skills, executable := input.CandidateSkillSHA256[evaluation.Skill], input.CandidateExecutableSHA256
	if arm == skillEvalBaselineArm {
		skills, executable = input.BaselineSkillSHA256[evaluation.Skill], input.BaselineExecutableSHA256
	}
	return &SkillEvalRun{Outcome: result.Outcome, SkillSHA256: skills, ExecutableSHA256: executable, DeterministicGrade: grade, RawSHA256: digest}, nil
}
