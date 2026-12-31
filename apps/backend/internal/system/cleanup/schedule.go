package cleanup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
)

const (
	legacyToolSettingsKey     = "tool_payload_retention"
	legacyArchivedSettingsKey = "archived_data_retention"
	legacyToolRuleID          = "legacy-tool-payload-retention"
	legacyArchivedRuleID      = "legacy-archived-data-retention"
)

// ScheduleUpdate is the revision-checked cleanup schedule write body.
type ScheduleUpdate struct {
	Revision     int64               `json:"revision"`
	Enabled      bool                `json:"enabled"`
	Scope        Scope               `json:"scope,omitempty"`
	Age          Age                 `json:"age,omitempty"`
	Categories   []CategorySelection `json:"categories,omitempty"`
	BackupChoice string              `json:"backup_choice,omitempty"`
}

// ErrAdoptionBlocked reports ambiguous legacy state that must be reviewed.
var ErrAdoptionBlocked = errors.New("adoption_blocked")

// IsAdopted reports whether legacy policy ownership has been transferred.
func (s *Service) IsAdopted(ctx context.Context) bool {
	if s == nil || !s.supported() {
		return false
	}
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil || r.Adoption == nil {
		return false
	}
	return r.Adoption.Adopted
}

// IsAdoptedTx reads scheduler ownership inside the legacy mutation transaction.
func (s *Service) IsAdoptedTx(ctx context.Context, tx *sqlx.Tx) bool {
	if s == nil || !s.supported() || tx == nil {
		return false
	}
	r, err := readRecord(ctx, tx)
	return err == nil && r.Adoption != nil && r.Adoption.Adopted
}

// SaveSchedule replaces any preserved legacy rules with one explicit schedule.
func (s *Service) SaveSchedule(ctx context.Context, update ScheduleUpdate) (*ScheduleView, error) {
	if !s.supported() {
		return nil, errors.New(errorCodeUnsupported)
	}
	release, err := s.enterAdmission()
	if err != nil {
		return nil, err
	}
	defer release()
	if err := s.generationGuard(); err != nil {
		return nil, err
	}
	now := s.now()
	var normalized NormalizedSelection
	if update.Enabled {
		switch update.BackupChoice {
		case backupChoiceBackup, backupChoiceSkip:
		case "":
			return nil, errors.New("backup_choice_required")
		default:
			return nil, errors.New("invalid_backup_choice")
		}
		value, err := NormalizeSelection(Selection{
			Scope: update.Scope, Age: update.Age, Categories: update.Categories,
		}, now)
		if err != nil {
			return nil, err
		}
		normalized = value
	}
	var view *ScheduleView
	_, err = s.change(ctx, func(r *record, _ *sqlx.Tx) error {
		current := r.Schedule
		revision := int64(0)
		if current != nil {
			revision = current.Revision
		}
		if update.Revision != revision {
			return errors.New("conflict")
		}
		next := &ScheduleState{
			Revision: revision + 1, Replaced: true,
			DisabledReason: "",
			RuleSetVersion: int(models.CurrentToolPayloadRuleSet),
		}
		if update.Enabled {
			next.Enabled = true
			next.Scope = normalized.Scope
			next.Age = update.Age
			next.Categories = cloneCategorySelections(update.Categories)
			next.BackupChoice = update.BackupChoice
			if update.BackupChoice == backupChoiceSkip {
				next.PreparationState = preparationReady
				next.ApprovedRevision = next.Revision
				due := now.Add(24 * time.Hour)
				next.NextDueAt = &due
			} else {
				next.PreparationState = statePending
			}
		} else {
			next.PreparationState = preparationNone
			next.DisabledReason = "disabled"
		}
		r.Schedule = next
		view = scheduleView(next)
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.notify()
	return view, nil
}

func cloneCategorySelections(in []CategorySelection) []CategorySelection {
	out := make([]CategorySelection, 0, len(in))
	for _, category := range in {
		copy := category
		if category.Age != nil {
			age := *category.Age
			copy.Age = &age
		}
		out = append(out, copy)
	}
	return out
}

// AdoptLegacy atomically claims scheduler ownership and preserves each legacy
// approval as a compatibility rule before disarming the legacy records.
func (s *Service) AdoptLegacy(ctx context.Context) error {
	if !s.supported() {
		return errors.New(errorCodeUnsupported)
	}
	release, err := s.enterAdmission()
	if err != nil {
		return err
	}
	defer release()
	if err := s.generationGuard(); err != nil {
		return err
	}
	now := s.now()
	var blockedReason string
	_, err = s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		if r.Adoption != nil && r.Adoption.Adopted {
			return nil
		}
		rules, disarm, reason, err := s.buildLegacyAdoption(ctx, tx, now)
		if err != nil {
			return err
		}
		if reason != "" {
			r.Adoption = &AdoptionState{Status: "blocked", Reason: reason}
			blockedReason = reason
			return nil
		}
		for key, raw := range disarm {
			if err := writeSettingsRawTx(ctx, tx, key, raw); err != nil {
				return err
			}
		}
		claimID := uuid.NewString()
		r.Adoption = &AdoptionState{
			Adopted: true, Status: "adopted", ClaimID: claimID,
			ClaimedAt: &now, AdoptedAt: &now, LegacyDisarmed: true,
		}
		replaced := r.Schedule != nil && r.Schedule.Replaced
		if r.Schedule == nil {
			r.Schedule = &ScheduleState{PreparationState: preparationNone, Enabled: false}
		}
		if !replaced {
			r.Schedule.Rules = rules
		}
		return nil
	})
	if err != nil {
		return err
	}
	if blockedReason != "" {
		return fmt.Errorf("%w: %s", ErrAdoptionBlocked, blockedReason)
	}
	return nil
}

func (s *Service) buildLegacyAdoption(
	ctx context.Context,
	tx *sqlx.Tx,
	now time.Time,
) ([]ScheduleRule, map[string]string, string, error) {
	var rules []ScheduleRule
	disarm := map[string]string{}
	toolRaw, toolExists, err := readSettingsRawTx(ctx, tx, legacyToolSettingsKey)
	if err != nil {
		return nil, nil, "", err
	}
	if toolExists {
		rule, blocked, parseErr := parseLegacyToolRule(toolRaw)
		if parseErr != nil {
			return nil, nil, "legacy_tool_state_invalid", nil
		}
		if blocked != "" {
			return nil, nil, blocked, nil
		}
		rules = append(rules, rule)
		disarmed, disarmErr := disarmLegacyRecord(toolRaw, "tool")
		if disarmErr != nil {
			return nil, nil, "legacy_tool_state_invalid", nil
		}
		disarm[legacyToolSettingsKey] = disarmed
	}
	archivedRaw, archivedExists, err := readSettingsRawTx(ctx, tx, legacyArchivedSettingsKey)
	if err != nil {
		return nil, nil, "", err
	}
	if archivedExists {
		rule, blocked, parseErr := parseLegacyArchivedRule(archivedRaw)
		if parseErr != nil {
			return nil, nil, "legacy_archived_state_invalid", nil
		}
		if blocked != "" {
			return nil, nil, blocked, nil
		}
		rules = append(rules, rule)
		disarmed, disarmErr := disarmLegacyRecord(archivedRaw, "archived")
		if disarmErr != nil {
			return nil, nil, "legacy_archived_state_invalid", nil
		}
		disarm[legacyArchivedSettingsKey] = disarmed
	}
	_ = now
	// Rules with no preserved due time stay paused until explicitly replaced.
	for index := range rules {
		if rules[index].Enabled && rules[index].NextDueAt == nil {
			rules[index].LastOutcome = "paused_no_due_at"
		}
	}
	return rules, disarm, "", nil
}

type legacyToolRecord struct {
	Version int `json:"version"`
	Policy  struct {
		Enabled  bool  `json:"enabled"`
		Age      Age   `json:"age"`
		Revision int64 `json:"revision"`
	} `json:"policy"`
	Preparation struct {
		State  string `json:"state"`
		Choice string `json:"choice"`
	} `json:"preparation"`
	ApprovedRevision int64      `json:"approved_revision"`
	Receipt          string     `json:"receipt"`
	NextDueAt        *time.Time `json:"next_due_at"`
	FirstMutation    bool       `json:"first_mutation"`
	Operation        *struct {
		State string `json:"state"`
	} `json:"operation"`
}

func parseLegacyToolRule(raw string) (ScheduleRule, string, error) {
	var record legacyToolRecord
	if err := json.Unmarshal([]byte(raw), &record); err != nil {
		return ScheduleRule{}, "", err
	}
	if record.Version != 1 && record.Version != 2 {
		return ScheduleRule{}, "", errors.New("invalid_version")
	}
	if err := record.Policy.Age.Validate(); err != nil {
		return ScheduleRule{}, "", err
	}
	operationRunning := record.Operation != nil && record.Operation.State == stateRunning
	blocked, err := legacyPreparationBlocked(operationRunning, record.Preparation.State)
	if err != nil || blocked != "" {
		return ScheduleRule{}, blocked, err
	}
	rule, err := buildLegacyToolRule(record)
	if err != nil {
		return ScheduleRule{}, "", err
	}
	return rule, "", nil
}

func legacyPreparationBlocked(operationRunning bool, prepState string) (string, error) {
	if operationRunning {
		return "legacy_operation_active", nil
	}
	if prepState == stateRunning || prepState == statePending {
		return "legacy_preparation_running", nil
	}
	switch prepState {
	case "", preparationNone, statePending, stateFailed, preparationReady:
		return "", nil
	default:
		return "", errors.New("invalid_preparation")
	}
}

func buildLegacyToolRule(record legacyToolRecord) (ScheduleRule, error) {
	rule := ScheduleRule{
		ID: legacyToolRuleID, Source: "tool_payload_retention",
		Scope: ScopeInactive, Age: record.Policy.Age, PolicyRevision: record.Policy.Revision,
		RuleSetVersion: int(models.ToolPayloadRuleSetV1),
	}
	if record.Version == 1 {
		rule.Categories = []CategorySchedule{{ID: CategoryToolPayloads, Enabled: true, Age: record.Policy.Age}}
		return rule, nil
	}
	rule.Categories = []CategorySchedule{
		{ID: CategoryToolPayloads, Enabled: true, Age: record.Policy.Age},
		{ID: CategoryHistoricalDiffs, Enabled: true, Age: record.Policy.Age},
	}
	active := record.Policy.Enabled && record.Preparation.State == preparationReady &&
		record.ApprovedRevision == record.Policy.Revision &&
		legacyBackupApproved(record.Preparation.Choice, record.Receipt)
	if record.Policy.Enabled && !active {
		return ScheduleRule{}, errors.New("invalid_approval")
	}
	rule.Enabled = active
	rule.BackupChoice = record.Preparation.Choice
	rule.PreparationState = record.Preparation.State
	rule.Receipt = record.Receipt
	rule.ApprovedRevision = record.ApprovedRevision
	rule.FirstMutation = record.FirstMutation
	rule.NextDueAt = copyTime(record.NextDueAt)
	return rule, nil
}

func legacyBackupApproved(choice, receipt string) bool {
	return choice == backupChoiceSkip || receipt != ""
}

type legacyArchivedRecord struct {
	Version int `json:"version"`
	Policy  struct {
		CleanupSnapshots struct {
			Enabled bool `json:"enabled"`
			Age     struct {
				Days int `json:"days"`
			} `json:"age"`
		} `json:"cleanup_snapshots"`
		Messages struct {
			Enabled bool `json:"enabled"`
			Age     struct {
				Days int `json:"days"`
			} `json:"age"`
		} `json:"message_metadata"`
		Revision int64 `json:"revision"`
	} `json:"policy"`
	Preparation struct {
		State  string `json:"state"`
		Choice string `json:"choice"`
	} `json:"preparation"`
	ApprovedRevision  int64      `json:"approved_revision"`
	Receipt           string     `json:"receipt"`
	NextDueAt         *time.Time `json:"next_due_at"`
	StoredPolicyReset bool       `json:"stored_policy_reset"`
	FirstMutation     bool       `json:"first_mutation"`
	Operation         *struct {
		State string `json:"state"`
	} `json:"operation"`
}

func parseLegacyArchivedRule(raw string) (ScheduleRule, string, error) {
	var record legacyArchivedRecord
	if err := json.Unmarshal([]byte(raw), &record); err != nil {
		return ScheduleRule{}, "", err
	}
	if record.Version != 1 || record.StoredPolicyReset {
		return ScheduleRule{}, "", errors.New("invalid_version")
	}
	operationRunning := record.Operation != nil && record.Operation.State == stateRunning
	blocked, err := legacyPreparationBlocked(operationRunning, record.Preparation.State)
	if err != nil || blocked != "" {
		return ScheduleRule{}, blocked, err
	}
	var shape struct {
		Policy map[string]json.RawMessage `json:"policy"`
	}
	if json.Unmarshal([]byte(raw), &shape) != nil || len(shape.Policy) == 0 {
		return ScheduleRule{}, "", errors.New("invalid_stored_policy")
	}
	for key := range shape.Policy {
		switch key {
		case "cleanup_snapshots", "message_metadata", "revision":
		default:
			return ScheduleRule{}, "", errors.New("invalid_stored_policy")
		}
	}
	if _, ok := shape.Policy["cleanup_snapshots"]; !ok {
		record.Policy.CleanupSnapshots.Age.Days = 7
	}
	if _, ok := shape.Policy["message_metadata"]; !ok {
		record.Policy.Messages.Age.Days = 14
	}
	rule, err := buildLegacyArchivedRule(record)
	if err != nil {
		return ScheduleRule{}, "", err
	}
	return rule, "", nil
}

func buildLegacyArchivedRule(record legacyArchivedRecord) (ScheduleRule, error) {
	snapshotAge := Age{Value: record.Policy.CleanupSnapshots.Age.Days, Unit: AgeUnitDays}
	messageAge := Age{Value: record.Policy.Messages.Age.Days, Unit: AgeUnitDays}
	if err := snapshotAge.Validate(); err != nil {
		return ScheduleRule{}, err
	}
	if err := messageAge.Validate(); err != nil {
		return ScheduleRule{}, err
	}
	anyEnabled := record.Policy.CleanupSnapshots.Enabled || record.Policy.Messages.Enabled
	active := anyEnabled && record.Preparation.State == preparationReady &&
		record.ApprovedRevision == record.Policy.Revision &&
		legacyBackupApproved(record.Preparation.Choice, record.Receipt)
	if record.Preparation.State == preparationReady && !active {
		return ScheduleRule{}, errors.New("invalid_approval")
	}
	return ScheduleRule{
		ID: legacyArchivedRuleID, Source: "archived_data_retention",
		Scope: ScopeFinishedOrArchived, PolicyRevision: record.Policy.Revision,
		Categories: []CategorySchedule{
			{ID: CategoryCleanupJobs, Enabled: record.Policy.CleanupSnapshots.Enabled, Age: snapshotAge},
			{ID: CategoryToolPayloads, Enabled: record.Policy.Messages.Enabled, Age: messageAge},
		},
		Enabled: active, BackupChoice: record.Preparation.Choice,
		PreparationState: record.Preparation.State, Receipt: record.Receipt,
		ApprovedRevision: record.ApprovedRevision, FirstMutation: record.FirstMutation,
		NextDueAt: copyTime(record.NextDueAt), Age: messageAge,
		RuleSetVersion: int(models.ToolPayloadRuleSetV1),
	}, nil
}

func copyTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func disarmLegacyRecord(raw, family string) (string, error) {
	var object map[string]any
	if err := json.Unmarshal([]byte(raw), &object); err != nil {
		return "", err
	}
	policy, _ := object["policy"].(map[string]any)
	if policy == nil {
		return "", errors.New("missing_policy")
	}
	if family == "tool" {
		policy["enabled"] = false
	} else {
		for _, target := range []string{"cleanup_snapshots", "message_metadata"} {
			if value, ok := policy[target].(map[string]any); ok {
				value["enabled"] = false
			}
		}
	}
	object["preparation"] = map[string]any{"state": preparationNone, "choice": ""}
	object["approved_revision"] = 0
	object["receipt"] = ""
	object["first_mutation"] = false
	delete(object, "next_due_at")
	delete(object, "operation")
	delete(object, "last_analysis")
	delete(object, "last_run")
	delete(object, "progress")
	encoded, err := json.Marshal(object)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func readSettingsRawTx(ctx context.Context, tx *sqlx.Tx, key string) (string, bool, error) {
	var raw string
	err := tx.GetContext(ctx, &raw, tx.Rebind(`SELECT value FROM settings WHERE key=?`), key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return raw, true, nil
}

func writeSettingsRawTx(ctx context.Context, tx *sqlx.Tx, key, raw string) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO settings(key,value,updated_at) VALUES(?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at`), key, raw)
	return err
}

// CheckSchedule runs one worker tick for tests and background checks.
func (s *Service) CheckSchedule(ctx context.Context) error { return s.tick(ctx) }

func (s *Service) stepSchedule(ctx context.Context) error {
	if !s.supported() {
		return nil
	}
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil || r.Schedule == nil {
		return err
	}
	if (r.ActiveRun != nil && r.ActiveRun.State == stateRunning) ||
		(r.Operation != nil && r.Operation.State == stateRunning) {
		return nil
	}
	if r.Schedule.Enabled && r.Schedule.PreparationState == statePending {
		return s.prepareSchedule(ctx, r.Schedule.Revision)
	}
	return s.claimDueSchedule(ctx)
}

func (s *Service) prepareSchedule(ctx context.Context, revision int64) error {
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil || r.Schedule == nil || r.Schedule.Revision != revision ||
		!r.Schedule.Enabled || r.Schedule.PreparationState != statePending {
		return err
	}
	if s.opts.CreateBackup == nil || s.opts.VerifyBackup == nil {
		return s.failSchedulePreparation(ctx, revision, "backup_unavailable")
	}
	ready, err := s.checkScheduleBackupSpace(ctx, revision)
	if err != nil || !ready {
		return err
	}
	receipt, prepared, err := s.prepareScheduleReceipt(ctx, revision)
	if err != nil || !prepared {
		return err
	}
	return s.finalizeSchedulePreparation(ctx, revision, receipt, s.now())
}

func (s *Service) checkScheduleBackupSpace(ctx context.Context, revision int64) (bool, error) {
	before, _ := s.measureVolumes(ctx)
	requirement, reqErr := s.preparationRequirement(ctx, before)
	if reqErr != nil {
		return false, s.failSchedulePreparation(ctx, revision, "capacity_unknown")
	}
	free, freeErr := s.availableSpace()
	if freeErr != nil {
		return false, s.failSchedulePreparation(ctx, revision, "capacity_unknown")
	}
	if free < requirement {
		return false, s.failSchedulePreparation(ctx, revision, "insufficient_space")
	}
	return true, nil
}

func (s *Service) prepareScheduleReceipt(ctx context.Context, revision int64) (string, bool, error) {
	receipt, err := s.opts.CreateBackup(ctx)
	if ctx.Err() != nil {
		return "", false, nil
	}
	if err != nil {
		return "", false, s.failSchedulePreparation(ctx, revision, "backup_failed")
	}
	if err := s.opts.VerifyBackup(ctx, receipt); err != nil {
		if ctx.Err() != nil {
			return "", false, nil
		}
		return "", false, s.failSchedulePreparation(ctx, revision, "backup_unverified")
	}
	return receipt, true, nil
}

func (s *Service) finalizeSchedulePreparation(ctx context.Context, revision int64, receipt string, now time.Time) error {
	release, err := s.enterAdmission()
	if err != nil {
		return err
	}
	defer release()
	_, err = s.change(ctx, func(r *record, _ *sqlx.Tx) error {
		if r.Schedule == nil || r.Schedule.Revision != revision || r.Schedule.PreparationState != statePending {
			return nil
		}
		if r.Schedule.BackupChoice != backupChoiceBackup {
			return nil
		}
		r.Schedule.PreparationState = preparationReady
		r.Schedule.ApprovedRevision = r.Schedule.Revision
		r.Schedule.Receipt = receipt
		due := now.Add(24 * time.Hour)
		r.Schedule.NextDueAt = &due
		r.Schedule.LastOutcome = "prepared"
		return nil
	})
	return err
}

func (s *Service) failSchedulePreparation(ctx context.Context, revision int64, code string) error {
	release, err := s.enterAdmission()
	if err != nil {
		return err
	}
	defer release()
	_, err = s.change(ctx, func(r *record, _ *sqlx.Tx) error {
		if r.Schedule == nil || r.Schedule.Revision != revision || r.Schedule.PreparationState != statePending {
			return nil
		}
		r.Schedule.Enabled = false
		r.Schedule.PreparationState = stateFailed
		r.Schedule.ApprovedRevision = 0
		r.Schedule.Receipt = ""
		r.Schedule.NextDueAt = nil
		r.Schedule.LastOutcome = code
		r.Schedule.DisabledReason = code
		return nil
	})
	return err
}

func (s *Service) claimDueSchedule(ctx context.Context) error {
	release, err := s.enterAdmission()
	if err != nil {
		return err
	}
	defer release()
	now := s.now()
	var claimed *Run
	_, err = s.change(ctx, func(r *record, _ *sqlx.Tx) error {
		claimed = s.claimDueScheduleRecord(r, now)
		return nil
	})
	if err != nil {
		return err
	}
	if claimed != nil {
		s.notify()
	}
	return nil
}

func (s *Service) claimDueScheduleRecord(r *record, now time.Time) *Run {
	if runRunning(r.ActiveRun) || operationRunning(r.Operation) {
		return nil
	}
	schedule := r.Schedule
	if schedule == nil {
		return nil
	}
	next := now.Add(24 * time.Hour)
	if scheduleNewDue(schedule, now) {
		return s.claimNewSchedule(r, schedule, now, next)
	}
	return s.claimLegacyScheduleRule(r, schedule, now, next)
}

func scheduleNewDue(schedule *ScheduleState, now time.Time) bool {
	return schedule.Enabled && schedule.PreparationState == preparationReady &&
		schedule.NextDueAt != nil && !now.Before(*schedule.NextDueAt)
}

func (s *Service) claimNewSchedule(r *record, schedule *ScheduleState, now, next time.Time) *Run {
	selection, err := selectionFromNewSchedule(schedule, now)
	if err != nil {
		schedule.LastOutcome = outcomeInvalidSchedule
		schedule.DisabledReason = err.Error()
		schedule.NextDueAt = &next
		return nil
	}
	run := newScheduledRun(
		"new", schedule.Revision, selection, schedule.BackupChoice, schedule.Receipt,
		*schedule.NextDueAt, now, s.currentGeneration(), false,
	)
	schedule.NextDueAt = &next
	schedule.LastOutcome = "due"
	r.ActiveRun = run
	return cloneRun(run)
}

func legacyRuleDue(rule *ScheduleRule, now time.Time) bool {
	return rule.Enabled && rule.PreparationState == preparationReady &&
		rule.NextDueAt != nil && !now.Before(*rule.NextDueAt)
}

func (s *Service) claimLegacyScheduleRule(r *record, schedule *ScheduleState, now, next time.Time) *Run {
	for index := range schedule.Rules {
		rule := &schedule.Rules[index]
		if !legacyRuleDue(rule, now) {
			continue
		}
		selection, err := selectionFromLegacyRule(rule, now)
		if err != nil {
			rule.LastOutcome = outcomeInvalidSchedule
			rule.NextDueAt = &next
			schedule.LastOutcome = outcomeInvalidSchedule
			continue
		}
		return s.claimLegacyRule(r, schedule, rule, selection, now, next)
	}
	return nil
}

func (s *Service) claimLegacyRule(
	r *record,
	schedule *ScheduleState,
	rule *ScheduleRule,
	selection NormalizedSelection,
	now, next time.Time,
) *Run {
	due := now
	run := newScheduledRun(
		rule.ID, schedule.Revision, selection, rule.BackupChoice, rule.Receipt,
		*rule.NextDueAt, now, s.currentGeneration(), rule.FirstMutation,
	)
	rule.LastDueAt = &due
	rule.NextDueAt = &next
	rule.LastOutcome = "due"
	schedule.LastOutcome = "legacy_due"
	r.ActiveRun = run
	return cloneRun(run)
}
