package cleanup

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

func newScheduledRun(
	target string,
	revision int64,
	selection NormalizedSelection,
	backupChoice, receipt string,
	dueAt, now time.Time,
	generation uint64,
	firstMutation bool,
) *Run {
	id := uuid.NewString()
	if backupChoice != backupChoiceBackup {
		backupChoice = backupChoiceSkip
	}
	run := &Run{
		ID: id, RequestID: "schedule:" + target + ":" + dueAt.UTC().Format(time.RFC3339Nano),
		PreviewID: id, ActorID: "scheduler", Generation: generation,
		Selection: selection, BackupChoice: backupChoice, ShrinkRequested: false,
		State: stateRunning, Phase: phasePreparing, CancelAllowed: true,
		StartedAt: now, UpdatedAt: now, Skipped: map[string]int64{},
		Backup:         BackupResult{Choice: backupChoice, State: "skipped"},
		Cleanup:        CleanupResult{State: statePending},
		Shrink:         ShrinkResult{Requested: false, State: stateNotRequested},
		ScheduleTarget: target, ScheduleRevision: revision,
	}
	if backupChoice == backupChoiceBackup {
		run.Backup.State = statePending
		run.BackupReceipt = receipt
		run.BackupTrusted = firstMutation
	}
	return run
}

func selectionFromNewSchedule(schedule *ScheduleState, now time.Time) (NormalizedSelection, error) {
	return normalizeSelection(Selection{
		Scope: schedule.Scope, Age: schedule.Age, Categories: schedule.Categories,
	}, now, schedule.RuleSetVersion)
}

func selectionFromLegacyRule(rule *ScheduleRule, now time.Time) (NormalizedSelection, error) {
	baseAge := rule.Age
	categories := make([]CategorySelection, 0, len(rule.Categories))
	for _, category := range rule.Categories {
		age := category.Age
		if age.Value == 0 {
			age = baseAge
		}
		if baseAge.Value == 0 && category.Enabled {
			baseAge = age
		}
		ageCopy := age
		categories = append(categories, CategorySelection{
			ID: category.ID, Enabled: category.Enabled, Age: &ageCopy,
		})
	}
	if baseAge.Value == 0 {
		baseAge = Age{Value: 30, Unit: AgeUnitDays}
	}
	return normalizeSelection(Selection{
		Scope: rule.Scope, Age: baseAge, Categories: categories,
	}, now, rule.RuleSetVersion)
}

func scheduleRunValid(r *record, run *Run) bool {
	if run.ScheduleTarget == "" {
		return true
	}
	schedule := r.Schedule
	if schedule == nil || schedule.Revision != run.ScheduleRevision {
		return false
	}
	if run.ScheduleTarget == "new" {
		return newScheduleRunValid(schedule, run)
	}
	for index := range schedule.Rules {
		rule := &schedule.Rules[index]
		if rule.ID == run.ScheduleTarget {
			return legacyScheduleRunValid(rule, run)
		}
	}
	return false
}

func newScheduleRunValid(schedule *ScheduleState, run *Run) bool {
	if !schedule.Enabled || schedule.PreparationState != preparationReady {
		return false
	}
	if schedule.ApprovedRevision != schedule.Revision {
		return false
	}
	return schedule.BackupChoice == backupChoiceSkip || run.BackupReceipt == schedule.Receipt
}

func legacyScheduleRunValid(rule *ScheduleRule, run *Run) bool {
	if !rule.Enabled || rule.PreparationState != preparationReady || rule.ApprovedRevision != rule.PolicyRevision {
		return false
	}
	if rule.BackupChoice == backupChoiceBackup {
		return run.BackupReceipt == rule.Receipt
	}
	return rule.BackupChoice == backupChoiceSkip && run.BackupReceipt == ""
}

func updateScheduleRunOutcome(r *record, run *Run, state, phase, code string) {
	if r.Schedule == nil || run.ScheduleTarget == "" {
		return
	}
	outcome := scheduledOutcome(state)
	backupFailed := phase == "backup_failed" && run.BackupChoice == backupChoiceBackup
	if backupFailed && code != "" {
		outcome = code
	}
	if run.ScheduleTarget == "new" {
		if r.Schedule.Revision != run.ScheduleRevision {
			return
		}
		r.Schedule.LastOutcome = outcome
		if backupFailed {
			r.Schedule.Enabled = false
			r.Schedule.PreparationState = stateFailed
			r.Schedule.ApprovedRevision = 0
			r.Schedule.Receipt = ""
			r.Schedule.NextDueAt = nil
			r.Schedule.DisabledReason = code
		}
		return
	}
	for index := range r.Schedule.Rules {
		rule := &r.Schedule.Rules[index]
		if rule.ID != run.ScheduleTarget {
			continue
		}
		rule.LastOutcome = outcome
		if backupFailed {
			rule.Enabled = false
			rule.PreparationState = stateFailed
			rule.NextDueAt = nil
		}
		r.Schedule.LastOutcome = outcome
		return
	}
}

func (s *Service) stepScheduledScan(ctx context.Context, id string) error {
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return err
	}
	run := r.ActiveRun
	if !runningScheduledScan(run, id) {
		return nil
	}
	limits := PageLimits{MaxRows: s.opts.PageRows, MaxBytes: s.opts.PageBytes}
	page, err := s.opts.Candidates.PreviewPage(ctx, run.Selection, run.ScanCursor, run.ScanUpper, limits)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		s.logFailure(ctx, "scheduled database cleanup scan failed", err)
		code := "scan_failed"
		if strings.Contains(err.Error(), errorCodeDatabaseChanged) {
			code = errorCodeDatabaseChanged
		}
		return s.failRunPhase(ctx, id, phasePreparing, code)
	}
	if page.Next == run.ScanCursor && !page.Done {
		return s.failRunPhase(ctx, id, phasePreparing, "analysis_stalled")
	}
	now := s.now()
	_, err = s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		current := r.ActiveRun
		if !runningScheduledScan(current, id) {
			return nil
		}
		return s.applyScheduledScanPage(ctx, r, tx, current, page, now)
	})
	return err
}

func runningScheduledScan(run *Run, id string) bool {
	return run != nil && run.ID == id && run.State == stateRunning && run.Phase == phasePreparing &&
		run.ScheduleTarget != "" && !run.ScanDone
}

func (s *Service) applyScheduledScanPage(
	ctx context.Context,
	r *record,
	tx *sqlx.Tx,
	current *Run,
	page CandidatePage,
	now time.Time,
) error {
	manifest, ok, err := s.validateScheduledScanRecord(ctx, r, tx, current, now)
	if err != nil || !ok {
		return err
	}
	if current.ScanUpper.SchemaVersion == 0 && page.Upper.SchemaVersion != 0 {
		current.ScanUpper = page.Upper
	}
	if selectedUnavailable(current.Selection, page.UnavailableCategories) != "" {
		finalizeRunInRecord(ctx, r, tx, current, stateFailed, "unsupported_category", "unsupported_category", now, nil)
		return nil
	}
	accepted := mergeScheduledScanPage(current, page)
	if incomplete := scheduledScanIncomplete(current, page); incomplete != "" {
		current.Coverage.Partial = true
		current.Coverage.Reason = incomplete
		finalizeRunInRecord(ctx, r, tx, current, stateFailed, "scan_incomplete", incomplete, now, nil)
		return nil
	}
	if err := appendScheduledScanItems(ctx, tx, current, accepted, manifest); err != nil {
		return err
	}
	current.ManifestDigest = manifest.Digest
	current.ScanCursor = page.Next
	current.UpdatedAt = now
	if page.Done {
		current.ScanDone = true
		current.Coverage.Complete = true
		current.Coverage.Partial = false
		current.Coverage.Reason = ""
	}
	return nil
}

func (s *Service) validateScheduledScanRecord(
	ctx context.Context,
	r *record,
	tx *sqlx.Tx,
	current *Run,
	now time.Time,
) (*Manifest, bool, error) {
	if !scheduleRunValid(r, current) {
		finalizeRunInRecord(ctx, r, tx, current, stateFailed, "schedule_changed", "schedule_changed", now, nil)
		return nil, false, nil
	}
	if current.Generation != s.currentGeneration() {
		finalizeRunInRecord(ctx, r, tx, current, stateFailed, errorCodeDatabaseChanged, errorCodeDatabaseChanged, now, nil)
		return nil, false, nil
	}
	manifest, err := ensureManifestHeaderTx(
		ctx, tx, current.PreviewID, current.Selection.Digest, current.Generation, current.StartedAt,
	)
	if err != nil {
		return nil, false, err
	}
	if manifest.SelectionDigest != current.Selection.Digest || manifest.Generation != current.Generation {
		finalizeRunInRecord(ctx, r, tx, current, stateFailed, "manifest_invalid", "manifest_invalid", now, nil)
		return nil, false, nil
	}
	return manifest, true, nil
}

func mergeScheduledScanPage(current *Run, page CandidatePage) []CandidateItem {
	if page.Skipped != nil {
		if current.Skipped == nil {
			current.Skipped = map[string]int64{}
		}
		for reason, count := range page.Skipped {
			current.Skipped[reason] += count
		}
	}
	accepted := acceptScheduledScanItems(current, page.Items)
	current.Coverage.Checked += int64(len(accepted))
	current.Coverage.Complete = false
	return accepted
}

func acceptScheduledScanItems(current *Run, items []CandidateItem) []CandidateItem {
	if current.Skipped == nil {
		current.Skipped = map[string]int64{}
	}
	accepted := make([]CandidateItem, 0, len(items))
	for _, item := range items {
		if !selectionEnablesCategory(current.Selection, item.Category) {
			current.Skipped["unexpected_category"]++
			continue
		}
		if item.Key == "" || item.Owner == "" {
			current.Skipped["invalid_candidate"]++
			continue
		}
		accepted = append(accepted, item)
	}
	return accepted
}

func scheduledScanIncomplete(current *Run, page CandidatePage) string {
	switch {
	case current.Skipped[skipReasonEligibilityBudget] > 0:
		return skipReasonEligibilityBudget
	case page.Done && page.Partial:
		return "scan_limit"
	case page.Done && page.LimitReached:
		return "work_budget"
	default:
		return ""
	}
}

func appendScheduledScanItems(
	ctx context.Context,
	tx *sqlx.Tx,
	current *Run,
	accepted []CandidateItem,
	manifest *Manifest,
) error {
	for _, group := range groupCandidatesByCategory(accepted) {
		_, header, err := appendManifestPageTx(ctx, tx, current.PreviewID, group.category, group.items)
		if err != nil {
			return err
		}
		manifest.Digest = header.Digest
		manifest.PageCount = header.PageCount
	}
	return nil
}

func selectedUnavailable(selection NormalizedSelection, unavailable map[string]string) string {
	for _, category := range selection.Categories {
		if category.Enabled {
			if reason, marked := unavailable[category.ID]; marked && reason != "" {
				return reason
			}
			if _, marked := unavailable[category.ID]; marked {
				return errorCodeUnsupported
			}
		}
	}
	return ""
}

func selectionEnablesCategory(selection NormalizedSelection, categoryID string) bool {
	for _, category := range selection.Categories {
		if category.ID == categoryID {
			return category.Enabled
		}
	}
	return false
}

func (s *Service) prepareScheduledRun(ctx context.Context, id string) error {
	now := s.now()
	before, _ := s.measureVolumes(ctx)
	_, err := s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		run := r.ActiveRun
		if run == nil || run.ID != id || run.State != stateRunning || run.Phase != phasePreparing {
			return nil
		}
		return s.applyScheduledRunPreparation(ctx, r, tx, run, before, now)
	})
	return err
}

func (s *Service) applyScheduledRunPreparation(
	ctx context.Context,
	r *record,
	tx *sqlx.Tx,
	run *Run,
	before volumeMeasure,
	now time.Time,
) error {
	if !scheduleRunValid(r, run) {
		finalizeRunInRecord(ctx, r, tx, run, stateFailed, "schedule_changed", "schedule_changed", now, nil)
		return nil
	}
	if reason, incomplete := scheduledCoverageIncomplete(run); incomplete {
		finalizeRunInRecord(ctx, r, tx, run, stateFailed, "scan_incomplete", reason, now, nil)
		return nil
	}
	manifest, valid := scheduledRunManifest(ctx, tx, run)
	if !valid {
		finalizeRunInRecord(ctx, r, tx, run, stateFailed, "manifest_invalid", "manifest_invalid", now, nil)
		return nil
	}
	copyBefore := before
	run.BeforeMeasurement = &copyBefore
	run.UpdatedAt = now
	if manifest.PageCount == 0 {
		run.Backup = BackupResult{Choice: backupChoiceSkip, State: "skipped"}
		run.Cleanup.State = stateSucceeded
		run.Phase = phaseFinalizing
		return nil
	}
	if run.BackupChoice == backupChoiceBackup {
		if run.BackupTrusted {
			size, unavailable := backupReceiptSummary(run.BackupReceipt)
			run.Backup = BackupResult{
				Choice: backupChoiceBackup, State: backupStateVerified, Verified: true,
				SizeBytes: size, UnavailableTurns: unavailable,
			}
			startScheduledRemoval(run)
			return nil
		}
		if !prepareScheduledBackup(run) {
			finalizeRunInRecord(ctx, r, tx, run, stateFailed, "backup_failed", "backup_unavailable", now, nil)
		}
		return nil
	}
	startScheduledRemoval(run)
	return nil
}

func scheduledCoverageIncomplete(run *Run) (string, bool) {
	if run.Coverage.Complete && !run.Coverage.Partial && run.Skipped[skipReasonEligibilityBudget] == 0 {
		return "", false
	}
	reason := run.Coverage.Reason
	if run.Skipped[skipReasonEligibilityBudget] > 0 {
		reason = skipReasonEligibilityBudget
	}
	if reason == "" {
		reason = "scan_incomplete"
	}
	return reason, true
}

func scheduledRunManifest(ctx context.Context, tx *sqlx.Tx, run *Run) (*Manifest, bool) {
	manifest, err := readManifestHeaderTx(ctx, tx, run.PreviewID)
	if err != nil {
		return nil, false
	}
	if manifest.Generation != run.Generation ||
		manifest.SelectionDigest != run.Selection.Digest ||
		manifest.Digest != run.ManifestDigest {
		return nil, false
	}
	if err := verifyManifestIntegrityTx(ctx, tx, run.PreviewID, manifest); err != nil {
		return nil, false
	}
	return manifest, true
}

func prepareScheduledBackup(run *Run) bool {
	if strings.TrimSpace(run.BackupReceipt) == "" {
		return false
	}
	size, unavailable := backupReceiptSummary(run.BackupReceipt)
	run.Backup = BackupResult{
		Choice: backupChoiceBackup, State: backupStateVerifying,
		SizeBytes: size, UnavailableTurns: unavailable,
	}
	run.Phase = phaseVerifyingBackup
	return true
}

func startScheduledRemoval(run *Run) {
	if run.BackupChoice != backupChoiceBackup {
		run.Backup = BackupResult{Choice: backupChoiceSkip, State: "skipped"}
	}
	run.Cleanup.State = stateRunning
	run.Shrink = ShrinkResult{Requested: false, State: stateNotRequested}
	run.Phase = phaseRemoving
}

func scheduledOutcome(state string) string {
	if state == "" {
		return stateFailed
	}
	return state
}
