package taskrail

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/tessariq/taskrail/internal/durabletx"
	"github.com/tessariq/taskrail/internal/repolock"
	"gopkg.in/yaml.v3"
)

// The durable layout-2 migration publisher
// (specs/v0.5.0.md#layout-compatibility-and-upgrade). Apply acquires the writer
// lock, rebuilds the exact candidate the preview reported, and publishes it
// through one durable transaction: the fenced marker lands after the originals
// are recorded and before any semantic byte, the candidate write set publishes
// and post-validates, and the strict final marker replaces the fence as the
// transaction's last semantic operation. An interruption leaves the shared
// recovery boundary exactly the retained evidence it needs.

// initMigrationCommand is the canonical command path owning the migration
// transaction, which is also the lock identity and the recovery validator's
// routing key.
const initMigrationCommand = "init"

// applyLayout2Upgrade publishes the gated upgrade candidate under the writer
// lock. The candidate is rebuilt inside the lock and every operator gate is
// re-validated against it, because the authoritative decisions are the ones
// made against the bytes the transaction actually publishes.
func (s *Service) applyLayout2Upgrade(in InitInput) (result InitResult, err error) {
	transactionID, err := newMigrationTransactionID()
	if err != nil {
		return InitResult{}, err
	}
	ctx := context.Background()
	lock, err := acquireMutationLock(ctx, repolock.Request{
		Repository:    s.paths.LockRepository(),
		Command:       initMigrationCommand,
		TransactionID: transactionID,
		Capability:    repolock.Capability{Commands: []string{initMigrationCommand}},
	})
	if err != nil {
		return InitResult{}, migrationLockError(err)
	}
	var committed bool
	defer func() {
		if releaseErr := lock.Release(); releaseErr != nil && err == nil {
			// A failed release after a committed migration strands the lock, but
			// the migration itself is complete on disk, exactly like the
			// recovery boundary's own release rule.
			err = WithMachineFailure(
				MachineFailure{Code: MachineCodeRepositoryInvalid, Applied: committed}, releaseErr)
		}
	}()

	candidate, err := buildLayout2MigrationCandidate(s.paths.RepoRoot)
	if err != nil {
		return InitResult{}, err
	}
	if err := candidate.addNewSkills(s.paths.RepoRoot, in.WithSkills); err != nil {
		return InitResult{}, err
	}
	if err := validateLayout2UpgradeApplyInputs(in, candidate); err != nil {
		return InitResult{}, err
	}
	if err := s.refuseIgnoredMarker(); err != nil {
		return InitResult{}, err
	}
	request, installed, err := s.migrationTransaction(in, candidate, transactionID)
	if err != nil {
		return InitResult{}, err
	}
	// durabletx requires existing directories. Empty ones that a failure leaves behind
	// do not get in the way of the next init.
	for _, dir := range []string{s.paths.SpecsDir, s.paths.TasksDir} {
		if err := ensureDir(s.paths.RepoRoot, dir); err != nil {
			return InitResult{}, err
		}
	}
	if _, err = durabletx.Run(ctx, lock, s.paths.LockRepository(), request); err != nil {
		return InitResult{}, s.mapMigrationFailure(transactionID, err)
	}
	committed = true

	validation, err := s.migratedValidation(candidate)
	if err = errors.Join(validatePublishedLayout2(s.paths.RepoRoot, candidate), err); err != nil {
		// The transaction committed; a failed read-back of the published bytes
		// reports an applied failure rather than a refusal that changed nothing.
		return InitResult{}, WithMachineFailure(
			MachineFailure{Code: MachineCodeRepositoryInvalid, Applied: true}, err)
	}
	result = layout2UpgradeResult(candidate)
	result.Outcome = InitMigrated
	result.Applied = true
	result.Validation = validation
	result.recordSkillInstall(installed)
	recordAppliedContinuationChoice(&result, in, candidate)
	return result, nil
}

// recordAppliedContinuationChoice fills the note entry the operator's selection
// resolved, so the applied result reports the decision it recorded where the
// preview reported the choices it offered.
func recordAppliedContinuationChoice(result *InitResult, in InitInput, candidate *Layout2MigrationCandidate) {
	if len(candidate.ContinuationNotes) == 0 {
		return
	}
	choice := continuationChoiceDrop
	if in.ExtractContinuationNotes {
		choice = continuationChoiceExtract
	}
	result.Notes[0].ContinuationAction = &choice
}

// migrationTransaction assembles the complete durable request: the fenced
// marker as the fence member, the state and note candidates, every new or
// refresh-classified skill with the backup of an edited one, and the consumed
// inputs whose byte stability the whole-set comparisons re-prove. It also
// returns the skill changes the transaction makes, for the applied report.
func (s *Service) migrationTransaction(in InitInput, candidate *Layout2MigrationCandidate, transactionID string) (durabletx.Request, SkillInstallResult, error) {
	fenceBytes, err := fencedMarkerBytes(candidate.Marker, transactionID)
	if err != nil {
		return durabletx.Request{}, SkillInstallResult{}, err
	}
	marker := durabletx.Member{
		Kind: durabletx.Managed, Reported: candidate.MarkerPath, Path: candidate.MarkerPath,
		Content: candidate.MarkerBytes, Fence: fenceBytes,
	}
	members := []durabletx.Member{marker, {
		Kind: durabletx.Managed, Reported: candidate.StatePath, Path: candidate.StatePath,
		Content: candidate.StateBytes,
	}}
	expected := map[string]string{
		candidate.MarkerPath: digestBytes(candidate.MarkerBytes),
		candidate.StatePath:  digestBytes(candidate.StateBytes),
	}
	notesMember := durabletx.Path{Kind: durabletx.Managed, Reported: candidate.NotesPath, Path: candidate.NotesPath}
	notesExpectedAbsent := false
	if !candidate.NotesPresent {
		notesExpectedAbsent = true
		notes := []byte(starterNotes())
		if in.ExtractContinuationNotes {
			notes = candidate.NotesExtractionBytes
		}
		members = append(members, durabletx.Member{
			Kind: durabletx.Managed, Reported: candidate.NotesPath, Path: candidate.NotesPath, Content: notes,
		})
		expected[candidate.NotesPath] = digestBytes(notes)
	}
	skillMembers, originals, installed, err := s.migrationSkillMembers(in, candidate)
	if err != nil {
		return durabletx.Request{}, SkillInstallResult{}, err
	}
	for _, skill := range skillMembers {
		members = append(members, skill)
		expected[skill.Reported] = digestBytes(skill.Content)
	}
	if candidate.StateAbsent {
		originals[candidate.StatePath] = ""
	}
	for logical, content := range candidate.SpecBytes {
		members = append(members, durabletx.Member{
			Kind: durabletx.Managed, Reported: logical, Path: logical, Content: content,
		})
		expected[logical] = digestBytes(content)
		originals[logical] = ""
	}
	// The artifact-ignore candidate joins the migration's one durable write
	// set, so it publishes, rolls back, and recovers with the layout it serves
	// and never lands beside an unfenced layout-2 marker (T-416). A preserving
	// decision is still byte-bound as consumed, so an external edit to an
	// already-managing .gitignore between preview and apply is refused rather
	// than silently overwritten.
	var consumed []durabletx.Path
	if ignore := candidate.Ignore; ignore != nil && ignore.bindable {
		if ignore.action == writeActionCreate || ignore.action == writeActionRefresh {
			members = append(members, durabletx.Member{
				Kind: durabletx.Worktree, Reported: gitignoreFile, Path: gitignoreFile, Content: ignore.candidate,
			})
			expected[gitignoreFile] = digestBytes(ignore.candidate)
		} else {
			consumed = append(consumed, durabletx.Path{Kind: durabletx.Worktree, Reported: gitignoreFile, Path: gitignoreFile})
		}
	}
	for logical := range candidate.TaskBytes {
		consumed = append(consumed, durabletx.Path{Kind: durabletx.Managed, Reported: logical, Path: logical})
	}
	for _, skill := range candidate.Skills {
		if skill.Outcome != migrationSkillParity {
			continue
		}
		// A committed parity mirror is byte-compared again at publication, so
		// the marker never publishes over a mirror that diverged since preview.
		consumed = append(consumed, durabletx.Path{Kind: durabletx.Worktree, Reported: skill.Path, Path: skill.Path})
	}
	if candidate.NotesPresent {
		consumed = append(consumed, notesMember)
	}
	return durabletx.Request{
		Command:  initMigrationCommand,
		Members:  members,
		Consumed: consumed,
		Validate: migrationValidator(expected, digestBytes(fenceBytes), candidate.NotesPath, notesExpectedAbsent, originals),
	}, installed, nil
}

// migrationValidator is the transaction's own command check: the recorded
// candidate digests are exactly the ones this migration decided, the fence
// digest is the fenced marker it named, a note destination classified absent is
// still recorded absent at preparation, and each path in originals had that
// digest at preparation, or was absent when it is empty.
func migrationValidator(expected map[string]string, fenceDigest, notesPath string, notesExpectedAbsent bool, originals map[string]string) func([]durabletx.Evidence) error {
	return func(snapshots []durabletx.Evidence) error {
		for _, snapshot := range snapshots {
			want, ok := expected[snapshot.Reported]
			if !ok {
				continue
			}
			if snapshot.CandidateSHA256 != want {
				return fmt.Errorf("candidate for %s does not match the migration decision", snapshot.Reported)
			}
			if original, bound := originals[snapshot.Reported]; bound && snapshot.OriginalSHA256 != original {
				return fmt.Errorf("%s changed since the upgrade read it; re-run the apply", snapshot.Reported)
			}
			if snapshot.Reported == markerRelPath() {
				if snapshot.FenceSHA256 != fenceDigest {
					return fmt.Errorf("fence bytes for %s do not match the migration decision", snapshot.Reported)
				}
			}
			if notesExpectedAbsent && snapshot.Reported == notesPath && snapshot.OriginalSHA256 != "" {
				return WithMachineErrorCode(MachineCodeDestinationExists, fmt.Errorf(
					"notes sidecar %s appeared since the preview; merge it manually or remove it, then re-run the apply", notesPath))
			}
		}
		if testHookMigrationCandidateValidated != nil {
			return testHookMigrationCandidateValidated()
		}
		return nil
	}
}

// testHookMigrationCandidateValidated runs at the end of the migration
// transaction's validator, after every recorded candidate digest is confirmed.
// The engine invokes that validator once per pass, and a Run invokes it
// exactly twice: once over the preparation evidence (before any byte is
// published) and once after the candidate bytes — including the artifacts
// ignore — have published but before the fenced marker's final bytes replace
// the fence. Recovery never fires this closure: it runs the command's
// registered recovery validator instead. Tests must therefore gate on Run's
// invocation order/count, not assume a single call, to target the
// post-publication window.
var testHookMigrationCandidateValidated func() error

// migrationSkillMembers stamps the embedded package bytes for every
// destination that is new or refresh-classified, normalizing legacy and dual
// markers to the nested-only form, after a backup of each edited copy. The
// returned originals are the digests those paths must hold when the transaction
// records them, empty for a backup and a new skill: without them, an edit saved
// since the classification would be replaced while its backup holds the older
// text, and a new file of the user without any backup.
func (s *Service) migrationSkillMembers(in InitInput, candidate *Layout2MigrationCandidate) ([]durabletx.Member, map[string]string, SkillInstallResult, error) {
	var members []durabletx.Member
	originals := map[string]string{}
	installed := SkillInstallResult{}
	for _, skill := range candidate.Skills {
		if skill.Outcome == migrationSkillParity {
			continue
		}
		packaged, err := shippableSkillsFS.ReadFile(path.Join(shippableSkillsRoot, skill.PackageRel))
		if err != nil {
			return nil, nil, installed, err
		}
		stamped, err := stampSkillVersion(packaged, in.SkillVersion)
		if err != nil {
			return nil, nil, installed, fmt.Errorf("stamp migration skill %s: %w", skill.Path, err)
		}
		if err := validateAgentSkill(stamped); err != nil {
			return nil, nil, installed, fmt.Errorf("validate migration skill %s: %w", skill.Path, err)
		}
		if skill.Edited {
			backup, err := s.skillBackupMember(filepath.Join(s.paths.RepoRoot, filepath.FromSlash(skill.Path)), skill.Original)
			if err != nil {
				return nil, nil, installed, err
			}
			members = append(members, backup)
			originals[backup.Reported] = ""
			installed.BackedUp = append(installed.BackedUp, backup.Reported)
		}
		members = append(members, durabletx.Member{
			Kind: durabletx.Worktree, Reported: skill.Path, Path: skill.Path, Content: stamped,
		})
		if skill.Outcome == migrationSkillCreate {
			originals[skill.Path] = ""
			installed.Written = append(installed.Written, skill.Path)
			continue
		}
		originals[skill.Path] = digestBytes(skill.Original)
		if !bytes.Equal(skill.Original, stamped) {
			installed.Overwritten = append(installed.Overwritten, skill.Path)
		}
	}
	return members, originals, installed, nil
}

// fencedMarkerBytes renders the exact temporary shape the spec fixes for the
// in-progress fence and proves it decodes in that exact shape before the
// transaction can publish it.
func fencedMarkerBytes(marker Layout2Config, transactionID string) ([]byte, error) {
	fenced := marker
	fenced.MigrationFence = &Layout2MigrationFence{FromLayoutVersion: legacyLayoutVersion, TransactionID: transactionID}
	data, err := yaml.Marshal(fenced)
	if err != nil {
		return nil, fmt.Errorf("marshal fenced marker: %w", err)
	}
	decoded, err := decodeLayoutMarkerStrict(data)
	if err != nil || decoded.MigrationFence == nil || decoded.MigrationFence.TransactionID != transactionID {
		return nil, fmt.Errorf("validate fenced marker candidate: %v", err)
	}
	return data, nil
}

// validatePublishedLayout2 re-reads the published repository with the strict
// decoders, so the applied result attests the bytes that landed rather than the
// bytes the candidate intended.
func validatePublishedLayout2(root string, candidate *Layout2MigrationCandidate) error {
	violations := strictLayout2Violations(root, candidate.Marker.PlanningDir)
	if len(violations) > 0 {
		return fmt.Errorf("validate published layout 2: %s", strings.Join(violations.Messages(), "; "))
	}
	markerData, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(candidate.MarkerPath)))
	if err != nil {
		return fmt.Errorf("read published marker: %w", fsCause(err))
	}
	if !bytes.Equal(markerData, candidate.MarkerBytes) {
		return fmt.Errorf("published marker is not the candidate the preview reported")
	}
	stateData, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(candidate.Marker.PlanningDir), "STATE.md"))
	if err != nil {
		return fmt.Errorf("read published state: %w", fsCause(err))
	}
	if !bytes.Equal(stateData, candidate.StateBytes) {
		return fmt.Errorf("published state is not the candidate the preview reported")
	}
	for logical, want := range candidate.TaskBytes {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(logical)))
		if err != nil || !bytes.Equal(data, want) {
			return fmt.Errorf("published task %s is not the byte-preserved candidate: %w", logical, fsCause(err))
		}
	}
	return nil
}

// strictLayout2Violations decodes one repository's marker, state, and task set
// with the strict layout-2 readers and reports every violation.
func strictLayout2Violations(root, planningDir string) Violations {
	violations := make(Violations, 0)
	statePath, tasksPath := path.Join(planningDir, "STATE.md"), path.Join(planningDir, "tasks")
	markerData, err := os.ReadFile(filepath.Join(root, taskrailConfigDir, taskrailConfigFile))
	if err != nil {
		return append(violations, newViolation(MachineCodeRepositoryInvalid, markerRelPath(), "read published marker: %v", fsCause(err)))
	}
	marker, err := decodeLayoutMarkerStrict(markerData)
	if err != nil {
		return append(violations, newViolation(MachineCodeRepositoryInvalid, markerRelPath(), "validate published marker: %v", err))
	}
	if marker.MigrationFence != nil {
		violations = append(violations, newViolation(MachineCodeMigrationInProgress, markerRelPath(), "published marker still carries its migration fence"))
	}
	planning := filepath.Join(root, filepath.FromSlash(planningDir))
	stateData, err := os.ReadFile(filepath.Join(planning, "STATE.md"))
	if err != nil {
		return append(violations, newViolation(MachineCodeRepositoryInvalid, statePath, "read published state: %v", fsCause(err)))
	}
	state, _, err := decodeStateStrict(stateData)
	if err != nil {
		return append(violations, newViolation(MachineCodeRepositoryInvalid, statePath, "validate published state: %v", err))
	}
	entries, err := os.ReadDir(filepath.Join(planning, "tasks"))
	if err != nil {
		return append(violations, newViolation(MachineCodeRepositoryInvalid, tasksPath, "read published tasks: %v", fsCause(err)))
	}
	var tasks []*Task
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".md" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(planning, "tasks", entry.Name()))
		if err != nil {
			violations = append(violations, newViolation(violationTaskUnreadable, path.Join(tasksPath, entry.Name()), "read published task %s: %v", entry.Name(), fsCause(err)))
			continue
		}
		task, err := decodeMigrationTaskStrict(data)
		if err != nil {
			violations = append(violations, newViolation(violationTaskUnreadable, path.Join(tasksPath, entry.Name()), "validate published task %s: %v", entry.Name(), err))
			continue
		}
		tasks = append(tasks, task)
	}
	if err := validateMigrationStateTaskLinks(state.Frontmatter, tasks); err != nil {
		violations = append(violations, newViolation(violationStateDrift, statePath, "%v", err))
	}
	return violations
}

// validateInitRecovery is the init migration's registered recovery validator:
// accept-candidate is permitted only when the retained evidence still names the
// fenced marker, and the retained final marker bytes decode as the strict final
// layout-2 shape. It reads only recorded transaction evidence, never
// re-derived repository content.
func (s *Service) validateInitRecovery(transactionID string, snapshots []durabletx.Evidence) error {
	markerReported := markerRelPath()
	for _, snapshot := range snapshots {
		if snapshot.Kind != durabletx.Worktree || snapshot.Reported != markerReported || snapshot.CandidateSHA256 == "" {
			continue
		}
		data, err := os.ReadFile(s.paths.ConfigFile)
		if err != nil || digestBytes(data) != snapshot.CandidateSHA256 {
			return fmt.Errorf("local init marker no longer matches retained candidate")
		}
		marker, err := decodeLayoutMarkerStrict(data)
		if err != nil || marker.StorageMode != StorageLocal || marker.MigrationFence != nil {
			return fmt.Errorf("retained local init marker is invalid")
		}
		if err := s.validateRecoveredLocalSkills(snapshots); err != nil {
			return err
		}
		return nil
	}
	if s.hasLocalSkillRefreshMembers(snapshots) {
		return s.validateRecoveredLocalSkillRefresh(snapshots)
	}
	var found bool
	for _, snapshot := range snapshots {
		if snapshot.Kind != durabletx.Managed || snapshot.Reported != markerReported {
			continue
		}
		found = true
		if snapshot.FenceSHA256 == "" {
			return fmt.Errorf("migration transaction does not fence %s", markerReported)
		}
	}
	if !found {
		return fmt.Errorf("migration transaction does not publish %s", markerReported)
	}
	final, err := durabletx.RetainedCandidate(s.paths.LockRepository(), transactionID, durabletx.Managed, markerReported)
	if err != nil {
		return fmt.Errorf("read retained migration marker: %w", err)
	}
	marker, err := decodeLayoutMarkerStrict(final)
	if err != nil {
		return fmt.Errorf("retained migration marker is not a strict layout 2 marker: %w", err)
	}
	if marker.MigrationFence != nil {
		return fmt.Errorf("retained migration marker still carries a fence")
	}
	return nil
}

func (s *Service) hasLocalSkillRefreshMembers(snapshots []durabletx.Evidence) bool {
	foundSkill := false
	for _, snapshot := range snapshots {
		switch snapshot.Kind {
		case durabletx.Git:
			continue
		case durabletx.Worktree:
			if !s.isLocalSkillRefreshPath(snapshot.Reported) {
				return false
			}
			foundSkill = true
		default:
			return false
		}
	}
	return foundSkill
}

// isLocalSkillRefreshPath reports whether a forced local refresh may publish the
// path: an installed skill file or the backup of an edited one.
func (s *Service) isLocalSkillRefreshPath(reported string) bool {
	return isSkillDestination(reported) || strings.HasPrefix(reported, relPath(s.paths.RepoRoot, s.localSkillBackupDir())+"/")
}

func (s *Service) validateRecoveredLocalSkillRefresh(snapshots []durabletx.Evidence) error {
	for _, snapshot := range snapshots {
		if snapshot.Kind == durabletx.Worktree && !s.isLocalSkillRefreshPath(snapshot.Reported) {
			return fmt.Errorf("local skill refresh transaction publishes non-skill path %s", snapshot.Reported)
		}
	}
	plan, err := s.planLocalSkills()
	if err != nil {
		return err
	}
	if err := validateLocalSkillRefreshPlan(plan); err != nil {
		return err
	}
	return s.verifyLocalIgnored()
}

func (s *Service) validateRecoveredLocalSkills(snapshots []durabletx.Evidence) error {
	installed := false
	for _, snapshot := range snapshots {
		if snapshot.Kind == durabletx.Worktree && isSkillDestination(snapshot.Reported) {
			installed = true
			break
		}
	}
	if !installed {
		return nil
	}
	plan, err := s.planLocalSkills()
	if err != nil {
		return err
	}
	if err := validateFreshLocalSkillPlan(plan, localSkillRefresh, localSkillExclusionManaged); err != nil {
		return err
	}
	return s.verifyLocalIgnored()
}

// mapMigrationFailure classifies a durable migration outcome onto the command's
// registered error subset, carrying the typed whole-set snapshots and the
// recovery reference a refusal leaves behind. A fully rolled-back transaction
// keeps its own cause's classification: the repository is back to its
// originals, so what remains to report is why it rolled back.
func (s *Service) mapMigrationFailure(transactionID string, err error) error {
	var txErr *durabletx.Error
	if !errors.As(err, &txErr) {
		return err
	}
	code, ok := txErr.MachineCode()
	if !ok {
		if txErr.Kind == durabletx.KindRolledBack {
			failure := MachineFailureFor(txErr.Unwrap())
			failure.Snapshots = recoverySnapshots(txErr.Snapshots())
			return WithMachineFailure(failure, err)
		}
		code = MachineCodeRepositoryInvalid
	}
	failure := MachineFailure{
		Code:      code,
		Snapshots: recoverySnapshots(txErr.Snapshots()),
		Recovery:  s.recoveryRef(transactionID),
	}
	return WithMachineFailure(failure, err)
}

// migrationLockError maps the apply's lock acquisition refusals: the writer lock
// is the migration's first requirement, and its holders are inspected and
// cleared through the guarded lock surface.
func migrationLockError(err error) error {
	switch {
	case errors.Is(err, repolock.ErrHeld), errors.Is(err, repolock.ErrSameProcess):
		return WithMachineErrorCode(MachineCodeLockHeld, fmt.Errorf("%w; %s", err, lockStatusHint))
	case errors.Is(err, repolock.ErrMalformed):
		return unreadableLockError(err)
	default:
		return err
	}
}

func newMigrationTransactionID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate migration transaction id: %w", err)
	}
	return hex.EncodeToString(buf), nil
}
