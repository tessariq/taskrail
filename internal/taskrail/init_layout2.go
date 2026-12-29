package taskrail

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tessariq/taskrail/internal/repotx"
)

// The layout-2 upgrade surface of init (specs/v0.5.0.md#layout-compatibility-
// and-upgrade). A repository whose marker sits at this binary's current layout
// while a newer layout is modeled is upgradable: its flagless init becomes a
// complete, write-free preview of every operator decision — candidate paths,
// committed storage, the default broad review-round maximum, decoded
// continuation notes with their extract/drop choices, per-skill classifications,
// and the candidate's validation outcome — and its `--apply` validates every
// operator gate and then publishes the exact previewed candidate through the
// durable migration fence (init_layout2_apply.go).

// digestBytes is the digest over the exact candidate bytes a future apply
// would publish, so preview and apply name one candidate, not two computations.
func digestBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// upgradableCurrentLayout reports whether a found marker pins the legacy layout
// this binary can upgrade. Now that the current layout is the modeled maximum,
// a legacy marker routes here — onto the durable migration publisher — rather
// than inheriting planInit's non-strict scaffold migration, which would raise
// layout_version without the fence, the state-schema rewrite, or the
// continuation-note decision.
func upgradableCurrentLayout(cfg LayoutConfig) bool {
	return cfg.LayoutVersion == legacyLayoutVersion && legacyLayoutVersion < layout2Version
}

// initLayout2Upgrade serves the layout-2 upgrade preview and its gated apply.
// Both build the identical strict candidate from the same repository bytes, so
// the decisions an operator reads from the preview are exactly the ones the
// apply gates enforce.
func (s *Service) initLayout2Upgrade(in InitInput) (InitResult, error) {
	candidate, err := buildLayout2MigrationCandidate(s.paths.RepoRoot)
	if err != nil {
		// Refusals that already carry a code (path_blocked, destination_exists,
		// unsupported legacy input) keep it; strict-decode failures surface as
		// repository_invalid, the one conclusion that holds for bytes this
		// command could not read as a migratable layout.
		return InitResult{}, err
	}
	if err := candidate.addNewSkills(s.paths.RepoRoot, in.WithSkills); err != nil {
		return InitResult{}, err
	}
	if !in.Apply {
		if err := rejectUpgradeApplyInputs(in); err != nil {
			return InitResult{}, err
		}
		return s.reportLayout2UpgradePreview(candidate)
	}
	if err := validateLayout2UpgradeApplyInputs(in, candidate); err != nil {
		return InitResult{}, err
	}
	return s.applyLayout2Upgrade(in)
}

// reportLayout2UpgradePreview renders the candidate as the migration-preview
// result. Construction already round-trips the marker and state through the strict
// decoders, so a reported preview asserts the migration would publish decodable bytes.
func (s *Service) reportLayout2UpgradePreview(candidate *Layout2MigrationCandidate) (InitResult, error) {
	validation, err := s.migratedValidation(candidate)
	if err != nil {
		return InitResult{}, err
	}
	result := layout2UpgradeResult(candidate)
	result.Outcome = InitMigrationPreview
	result.Validation = validation
	return result, nil
}

// migratedValidation is what validate says once the candidate is published. The
// migration keeps the task files and refuses fewer findings than validate has (T-556).
func (s *Service) migratedValidation(candidate *Layout2MigrationCandidate) (*ValidationResult, error) {
	if len(candidate.SpecBytes) != 0 || candidate.StateAbsent {
		return s.completedValidation(candidate)
	}
	migrated := *s
	migrated.paths.LayoutVersion = layout2Version
	frontmatter, body, err := parseFrontmatter[StateFrontmatter](candidate.StateBytes)
	if err != nil {
		return nil, fmt.Errorf("parse state candidate: %w", err)
	}
	tasks, err := migrated.loadTasks()
	if err != nil {
		return nil, err
	}
	validation := migrated.validateInMemory(&State{Frontmatter: frontmatter, Body: body}, tasks)
	return &validation, nil
}

// completedValidation judges a candidate that adds files, which migratedValidation
// would look for on disk. The candidate already refused what the upgrade cannot add.
func (s *Service) completedValidation(candidate *Layout2MigrationCandidate) (*ValidationResult, error) {
	var tx initTransaction
	add := func(logical string, content []byte) {
		tx.published = append(tx.published, repotx.Candidate{Path: repotx.Path{Kind: repotx.Managed, Reported: logical}, Content: content})
	}
	add(candidate.StatePath, candidate.StateBytes)
	for logical, content := range candidate.SpecBytes {
		add(logical, content)
	}
	err := s.validateInitTransactionCandidate(&tx, LayoutConfig{
		LayoutVersion: layout2Version, SpecsDir: candidate.Marker.SpecsDir, PlanningDir: candidate.Marker.PlanningDir,
	}, nil)
	return &tx.validation, err
}

// layout2UpgradeResult is the shared projection of one layout-2 migration
// candidate: the exact paths, decisions, and facts preview and apply both
// report, so an operator comparing the two reads one set of facts.
func layout2UpgradeResult(candidate *Layout2MigrationCandidate) InitResult {
	notes := candidate.ContinuationNotes
	if notes == nil {
		// The contract's continuation_notes array is required and non-null.
		notes = []string{}
	}
	fileAction := noteActionCreateTemplate
	if candidate.NotesPresent {
		fileAction = noteActionPreserve
	}
	choices := []string{}
	if len(notes) > 0 {
		if !candidate.NotesPresent {
			choices = append(choices, continuationChoiceExtract)
		}
		choices = append(choices, continuationChoiceDrop)
	}
	var editedSkills []string
	for _, skill := range candidate.Skills {
		if skill.Edited {
			editedSkills = append(editedSkills, skill.Path)
		}
	}
	digest := digestBytes(candidate.MarkerBytes)
	return InitResult{
		FromVersion: legacyLayoutVersion,
		ToVersion:   layout2Version,
		Applied:     false,
		StorageMode: string(candidate.Marker.StorageMode),
		Config: InitConfig{
			Path:            candidate.MarkerPath,
			Action:          configActionMigrate,
			CandidateSHA256: digest,
		},
		Writes:            layout2UpgradeWrites(candidate),
		Notes:             []InitNote{{Path: candidate.NotesPath, FileAction: fileAction, ContinuationAction: nil, ContinuationChoices: choices}},
		Skills:            layout2UpgradeSkills(candidate),
		SkillExclusions:   []InitSkillExclusion{},
		ContinuationNotes: notes,
		Layout2Facts: &Layout2UpgradeFacts{
			ReviewMaxRounds: candidate.Marker.ImplementationReviewMaxRounds,
			StorageRoot:     committedStorageRoot,
			SpecsDir:        candidate.Marker.SpecsDir,
			PlanningDir:     candidate.Marker.PlanningDir,
			EditedSkills:    editedSkills,
		},
	}
}

// layout2UpgradeWrites inventories the candidate's complete path set in path
// order: the rewritten marker, the schema-2 state, the notes destination the
// outcome creates or preserves, every task file the migration preserves
// byte-for-byte, and the worktree-root .gitignore the migration manages
// through the same committed-mode ignore policy a fresh init uses. Skills stay
// out of this list: they are reported through their own classification
// inventory.
func layout2UpgradeWrites(candidate *Layout2MigrationCandidate) []WriteEntry {
	noteAction := writeActionCreate
	if candidate.NotesPresent {
		noteAction = writeActionPreserve
	}
	stateAction := writeActionRefresh
	if candidate.StateAbsent {
		stateAction = writeActionCreate
	}
	writes := []WriteEntry{
		{Path: candidate.MarkerPath, Kind: writeKindConfig, Action: writeActionRefresh},
		{Path: candidate.NotesPath, Kind: writeKindNote, Action: noteAction},
		{Path: candidate.StatePath, Kind: writeKindState, Action: stateAction},
	}
	for logical := range candidate.SpecBytes {
		writes = append(writes, WriteEntry{Path: logical, Kind: writeKindSpec, Action: writeActionCreate})
	}
	if candidate.Ignore != nil {
		writes = append(writes, WriteEntry{Path: gitignoreFile, Kind: writeKindConfig, Action: candidate.Ignore.action})
	}
	for logical := range candidate.TaskBytes {
		writes = append(writes, WriteEntry{Path: logical, Kind: writeKindTask, Action: writeActionPreserve})
	}
	slices.SortFunc(writes, func(a, b WriteEntry) int { return strings.Compare(a.Path, b.Path) })
	return writes
}

// layout2UpgradeSkills maps the candidate's classifications onto the skill
// inventory vocabulary: a committed parity mirror is preserved, every stamped,
// legacy-only, or matching-dual copy is refreshed by the combined forced
// install, and a missing skill is created with them. Blocking copies never reach
// here — classification refused them before the preview could report a decision.
func layout2UpgradeSkills(candidate *Layout2MigrationCandidate) []InitSkill {
	skills := make([]InitSkill, 0, len(candidate.Skills))
	for _, skill := range candidate.Skills {
		action := writeActionRefresh
		switch skill.Outcome {
		case migrationSkillParity:
			action = writeActionPreserve
		case migrationSkillCreate:
			action = writeActionCreate
		}
		skills = append(skills, InitSkill{Path: skill.Path, Action: action})
	}
	return skills
}

// addNewSkills adds the packaged files that a v0.4.0 project does not have, which the
// upgrade left out without a message (T-619). It does so if the operator asks for skills,
// or has to because a copy needs the refresh, so that the preview shows them too. An
// assistant directory without skills stays as it is while the other one has some.
func (c *Layout2MigrationCandidate) addNewSkills(root string, withSkills bool) error {
	if !withSkills && !slices.ContainsFunc(c.Skills, func(skill MigrationSkillCandidate) bool {
		return skill.Outcome == migrationSkillRefresh
	}) {
		return nil
	}
	files, err := packagedSkillFiles()
	if err != nil {
		return err
	}
	var added []MigrationSkillCandidate
	var obstacles skillObstacles
	for _, target := range shippableSkillTargets {
		directory := filepath.ToSlash(target)
		installed := map[string]bool{}
		for _, skill := range c.Skills {
			if strings.HasPrefix(skill.Path, directory+"/") {
				installed[skill.PackageRel] = true
			}
		}
		if len(installed) == 0 && len(c.Skills) > 0 {
			continue
		}
		for _, rel := range files {
			if installed[rel] {
				continue
			}
			destination := path.Join(directory, rel)
			obstacles.inspect(root, destination)
			added = append(added, MigrationSkillCandidate{Path: destination, Outcome: migrationSkillCreate, PackageRel: rel})
		}
	}
	if err := obstacles.refuse(); err != nil {
		return err
	}
	c.Skills = append(c.Skills, added...)
	slices.SortFunc(c.Skills, func(a, b MigrationSkillCandidate) int { return strings.Compare(a.Path, b.Path) })
	return nil
}

// rejectUpgradeApplyInputs keeps the preview honest: the quiescence assertion
// and the note selections are apply inputs, and a preview that accepted them
// would imply a recorded decision its own report leaves null.
func rejectUpgradeApplyInputs(in InitInput) error {
	if in.ConfirmQuiescent {
		return invalidArgumentsf("--confirm-quiescent asserts quiescence for the layout upgrade apply; it is invalid for a preview")
	}
	if in.ExtractContinuationNotes || in.DropContinuationNotes {
		return invalidArgumentsf("the continuation-note selection is recorded by the layout upgrade apply; re-run with --apply to select it")
	}
	return nil
}

// validateLayout2UpgradeApplyInputs enforces every operator gate the preview
// reported: explicit quiescence, exactly the note selection the decoded notes
// make applicable, and the combined forced skill install whenever a stamped
// copy requires normalization.
func validateLayout2UpgradeApplyInputs(in InitInput, candidate *Layout2MigrationCandidate) error {
	if !in.ConfirmQuiescent {
		return invalidArgumentsf("layout upgrade apply requires --confirm-quiescent: confirm every older Taskrail process able to touch this repository or its linked-worktree storage has stopped")
	}
	if err := validateUpgradeNoteSelection(in, candidate); err != nil {
		return err
	}
	for _, skill := range candidate.Skills {
		if skill.Outcome != migrationSkillRefresh {
			continue
		}
		if !in.WithSkills || !in.ForceSkills {
			return invalidArgumentsf("installed skill %s requires the combined forced refresh: taskrail init --apply --with-skills --force --confirm-quiescent", skill.Path)
		}
		break
	}
	return nil
}

func validateUpgradeNoteSelection(in InitInput, candidate *Layout2MigrationCandidate) error {
	notes := candidate.ContinuationNotes
	if in.ExtractContinuationNotes && in.DropContinuationNotes {
		return invalidArgumentsf("choose exactly one of --extract-continuation-notes or --drop-continuation-notes")
	}
	if len(notes) == 0 {
		option := "--extract-continuation-notes or --drop-continuation-notes"
		if in.ExtractContinuationNotes || in.DropContinuationNotes {
			if candidate.SourceStateSchema >= 2 {
				return invalidArgumentsf("source state is already schema 2, so %s does not apply", option)
			}
			return invalidArgumentsf("no continuation notes to preserve: %s is unnecessary", option)
		}
		return nil
	}
	if !in.ExtractContinuationNotes && !in.DropContinuationNotes {
		return invalidArgumentsf("decoded continuation notes require exactly one of --extract-continuation-notes or --drop-continuation-notes")
	}
	if in.ExtractContinuationNotes && candidate.NotesPresent {
		// The same refusal the extraction candidate itself produces: the merge
		// of human-owned prose is the operator's, never Taskrail's.
		return WithMachineErrorCode(MachineCodeDestinationExists, fmt.Errorf(
			"notes sidecar %s already exists; merge the continuation notes manually, then re-run with --drop-continuation-notes",
			candidate.NotesPath))
	}
	return nil
}

// rejectUpgradeOnlyInputs refuses the three layout-upgrade inputs everywhere the
// upgrade flow does not serve them, so an operator never has a flag silently
// accepted by an outcome that ignores it.
func rejectUpgradeOnlyInputs(in InitInput) error {
	if in.ConfirmQuiescent {
		return invalidArgumentsf("--confirm-quiescent asserts quiescence for the layout %d upgrade apply and is invalid here", layout2Version)
	}
	if in.ExtractContinuationNotes || in.DropContinuationNotes {
		return invalidArgumentsf("--extract-continuation-notes/--drop-continuation-notes record the layout %d note decision and are invalid here", layout2Version)
	}
	return nil
}
