package cleanup

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/system/maintenance"
)

type RunRequest struct {
	PreviewID    string `json:"preview_id"`
	RequestID    string `json:"request_id,omitempty"`
	BackupChoice string `json:"backup_choice,omitempty"`
	Shrink       bool   `json:"shrink,omitempty"`
}

func normalizeRunRequest(req RunRequest) (RunRequest, error) {
	if req.PreviewID == "" {
		return req, errors.New("preview_required")
	}
	switch req.BackupChoice {
	case "", backupChoiceBackup:
		req.BackupChoice = backupChoiceBackup
	case backupChoiceSkip:
		req.BackupChoice = backupChoiceSkip
	default:
		return req, errors.New("invalid_backup_choice")
	}
	return req, nil
}

// Run starts one reviewed one-time cleanup bound to an exact frozen preview.
func (s *Service) Run(ctx context.Context, req RunRequest, actor string) (RunView, error) {
	if !s.supported() || s.opts.Candidates == nil {
		return RunView{}, errors.New(errorCodeUnsupported)
	}
	release, admitErr := s.enterAdmission()
	if admitErr != nil {
		return RunView{}, admitErr
	}
	defer release()
	if err := s.generationGuard(); err != nil {
		return RunView{}, err
	}
	normalized, err := normalizeRunRequest(req)
	if err != nil {
		return RunView{}, err
	}
	existing, created, err := s.startRun(ctx, normalized, actor, s.now())
	if err != nil {
		return RunView{}, err
	}
	if existing != nil {
		return runView(existing), nil
	}
	if created == nil {
		return RunView{}, errors.New("conflict")
	}
	s.notify()
	return runView(created), nil
}

func (s *Service) startRun(ctx context.Context, req RunRequest, actor string, now time.Time) (*Run, *Run, error) {
	var existing *Run
	var created *Run
	_, err := s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		if req.RequestID != "" {
			if found := findRunByRequest(r, req.RequestID); found != nil {
				if !runMatchesRequest(found, req) {
					return errors.New("conflict")
				}
				existing = cloneRun(found)
				return nil
			}
		}
		if r.ActiveRun != nil && r.ActiveRun.State == stateRunning {
			return errors.New("busy")
		}
		run, err := validatePreviewForRun(ctx, tx, r, req, actor, now, s.currentGeneration())
		if err != nil {
			return err
		}
		if r.Operation != nil {
			r.Operation.ConsumedBy = run.ID
		}
		r.ActiveRun = run
		created = cloneRun(run)
		return nil
	})
	return existing, created, err
}
func runMatchesRequest(run *Run, req RunRequest) bool {
	return run.PreviewID == req.PreviewID && run.BackupChoice == req.BackupChoice &&
		run.ShrinkRequested == req.Shrink
}

func findRunByRequest(r *record, requestID string) *Run {
	for _, candidate := range []*Run{r.ActiveRun, r.LastRun} {
		if candidate != nil && candidate.RequestID == requestID {
			return candidate
		}
	}
	return nil
}

func validatePreviewForRun(
	ctx context.Context,
	tx *sqlx.Tx,
	r *record,
	req RunRequest,
	actor string,
	now time.Time,
	generation uint64,
) (*Run, error) {
	op := r.Operation
	if err := validatePreviewOperation(op, req, now, generation); err != nil {
		return nil, err
	}
	if err := validatePreviewManifest(ctx, tx, op, generation); err != nil {
		return nil, err
	}
	return newPendingRun(op, req, actor, now, generation), nil
}

func validatePreviewOperation(op *Operation, req RunRequest, now time.Time, generation uint64) error {
	if op == nil || op.Kind != operationKindAnalysis {
		return errors.New("preview_required")
	}
	if !previewComplete(op) {
		return errors.New("preview_incomplete")
	}
	if op.ID != req.PreviewID {
		return errors.New("stale_preview")
	}
	if !isCurrentToolPayloadRuleSet(op.Selection.RuleSetVersion) {
		return errors.New("stale_preview")
	}
	if op.ExpiresAt != nil && !now.Before(*op.ExpiresAt) {
		return errors.New("preview_expired")
	}
	if op.Generation != generation {
		return errors.New("stale_preview")
	}
	if op.ConsumedBy != "" {
		return errors.New("preview_consumed")
	}
	return nil
}

func previewComplete(op *Operation) bool {
	return op.State == stateSucceeded && !op.Partial && op.Coverage.Complete && !op.Coverage.Partial
}

func validatePreviewManifest(ctx context.Context, tx *sqlx.Tx, op *Operation, generation uint64) error {
	manifest, err := readManifestHeaderTx(ctx, tx, op.ID)
	if err != nil {
		return errors.New("stale_preview")
	}
	if !manifestMatchesPreview(manifest, op, generation) {
		return errors.New("stale_preview")
	}
	if err := verifyManifestIntegrityTx(ctx, tx, op.ID, manifest); err != nil {
		return errors.New("stale_preview")
	}
	return nil
}

func manifestMatchesPreview(manifest *Manifest, op *Operation, generation uint64) bool {
	return manifest.PreviewID == op.ID &&
		manifest.SelectionDigest == op.SelectionDigest &&
		manifest.Generation == op.Generation &&
		manifest.Generation == generation &&
		manifest.Digest != "" &&
		manifest.Digest == op.ManifestDigest
}

func newPendingRun(op *Operation, req RunRequest, actor string, now time.Time, generation uint64) *Run {
	runID := uuid.NewString()
	requestID := req.RequestID
	if requestID == "" {
		requestID = runID
	}
	return &Run{
		ID: runID, RequestID: requestID, PreviewID: op.ID, ActorID: actor,
		Generation: generation, Selection: op.Selection, ManifestDigest: op.ManifestDigest,
		BackupChoice: req.BackupChoice, ShrinkRequested: req.Shrink,
		State: stateRunning, Phase: phasePreparing, CancelAllowed: true,
		StartedAt: now, UpdatedAt: now, Skipped: map[string]int64{},
		Backup:  BackupResult{Choice: req.BackupChoice, State: statePending},
		Cleanup: CleanupResult{State: statePending},
		Shrink:  ShrinkResult{Requested: req.Shrink, State: shrinkInitialState(req.Shrink)},
	}
}

func shrinkInitialState(requested bool) string {
	if requested {
		return statePending
	}
	return stateNotRequested
}

func cloneRun(run *Run) *Run {
	copy := *run
	copy.Skipped = cloneCounts(run.Skipped)
	if run.BeforeMeasurement != nil {
		before := *run.BeforeMeasurement
		copy.BeforeMeasurement = &before
	}
	return &copy
}

func (s *Service) reconcileRuns(ctx context.Context) error {
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return err
	}
	run := r.ActiveRun
	if run == nil || run.State != stateRunning {
		return nil
	}
	if err := s.generationGuard(); err != nil {
		return s.failRunPhase(ctx, run.ID, run.Phase, "generation_unavailable")
	}
	if run.Generation != s.currentGeneration() {
		return s.failRunPhase(ctx, run.ID, run.Phase, errorCodeDatabaseChanged)
	}
	if run.CancelRequested && run.Phase != phaseShrinking {
		return s.finishRunCancelled(ctx, run.ID, s.now())
	}
	switch run.Phase {
	case phaseBackingUp, phaseVerifyingBackup:
		return s.failRunPhase(ctx, run.ID, "backup_failed", "backup_interrupted")
	case phaseShrinking:
		return s.finishShrinkFailure(ctx, run.ID, "shrink_interrupted")
	case phaseRemoving:
		if run.BackupChoice == backupChoiceBackup && !run.Backup.Verified {
			return s.failRunPhase(ctx, run.ID, "backup_failed", "backup_unverified")
		}
	}
	return nil
}

func (s *Service) stepRun(ctx context.Context, id string) error {
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return err
	}
	run := r.ActiveRun
	if run == nil || run.ID != id || run.State != stateRunning {
		return nil
	}
	if run.CancelRequested && run.Phase != phaseShrinking {
		return s.finishRunCancelled(ctx, id, s.now())
	}
	return s.dispatchRunPhase(ctx, id, run)
}

func (s *Service) dispatchRunPhase(ctx context.Context, id string, run *Run) error {
	switch run.Phase {
	case phasePreparing:
		if run.ScheduleTarget != "" && !run.ScanDone {
			return s.stepScheduledScan(ctx, id)
		}
		return s.prepareRun(ctx, id)
	case phaseBackingUp:
		return s.backupRun(ctx, id)
	case phaseVerifyingBackup:
		return s.verifyRunBackup(ctx, id)
	case phaseRemoving:
		return s.removeRunPage(ctx, id)
	case phaseFinalizing:
		return s.finishRunSucceeded(ctx, id)
	case phaseShrinking:
		return s.shrinkRun(ctx, id)
	default:
		return nil
	}
}

func (s *Service) prepareRun(ctx context.Context, id string) error {
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil || r.ActiveRun == nil || r.ActiveRun.ID != id || r.ActiveRun.Phase != phasePreparing {
		return err
	}
	if r.ActiveRun.ScheduleTarget != "" {
		return s.prepareScheduledRun(ctx, id)
	}
	now := s.now()
	before, _ := s.measureVolumes(ctx)
	if r.ActiveRun.BackupChoice == backupChoiceBackup {
		requirement, reqErr := s.preparationRequirement(ctx, before)
		if reqErr != nil {
			return s.failRunPhase(ctx, id, "backup_failed", "capacity_unknown")
		}
		free, freeErr := s.availableSpace()
		if freeErr != nil {
			return s.failRunPhase(ctx, id, "backup_failed", "capacity_unknown")
		}
		if free < requirement {
			return s.failRunPhase(ctx, id, "backup_failed", "insufficient_space")
		}
	}
	_, err = s.change(ctx, func(r *record, _ *sqlx.Tx) error {
		run := r.ActiveRun
		if run == nil || run.ID != id || run.State != stateRunning || run.Phase != phasePreparing {
			return nil
		}
		copyBefore := before
		run.BeforeMeasurement = &copyBefore
		run.UpdatedAt = now
		if run.BackupChoice == backupChoiceBackup {
			run.Backup = BackupResult{Choice: backupChoiceBackup, State: statePending}
			run.Phase = phaseBackingUp
			return nil
		}
		run.Backup = BackupResult{Choice: backupChoiceSkip, State: "skipped"}
		run.Cleanup.State = stateRunning
		run.Shrink.Requested = run.ShrinkRequested
		run.Shrink.State = shrinkInitialState(run.ShrinkRequested)
		run.Phase = phaseRemoving
		return nil
	})
	return err
}

func (s *Service) backupRun(ctx context.Context, id string) error {
	if s.opts.CreateBackup == nil {
		return s.failRunPhase(ctx, id, "backup_failed", "backup_unavailable")
	}
	receipt, err := s.opts.CreateBackup(ctx)
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		return s.failRunPhase(ctx, id, "backup_failed", "backup_failed")
	}
	size, unavailable := backupReceiptSummary(receipt)
	now := s.now()
	_, err = s.change(ctx, func(r *record, _ *sqlx.Tx) error {
		run := r.ActiveRun
		if run == nil || run.ID != id || run.State != stateRunning || run.Phase != phaseBackingUp {
			return nil
		}
		run.BackupReceipt = receipt
		run.Backup.State = backupStateVerifying
		run.Backup.SizeBytes = size
		run.Backup.UnavailableTurns = unavailable
		run.Phase = phaseVerifyingBackup
		run.UpdatedAt = now
		return nil
	})
	return err
}

func backupReceiptSummary(receipt string) (int64, int) {
	var parsed struct {
		SizeBytes        int64 `json:"size_bytes"`
		UnavailableTurns int   `json:"unavailable_turns"`
	}
	if json.Unmarshal([]byte(receipt), &parsed) != nil {
		return 0, 0
	}
	return parsed.SizeBytes, parsed.UnavailableTurns
}

func (s *Service) verifyRunBackup(ctx context.Context, id string) error {
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil || r.ActiveRun == nil || r.ActiveRun.ID != id || r.ActiveRun.Phase != phaseVerifyingBackup {
		return err
	}
	release, ok := maintenance.ForPool(s.pool).TryAcquire()
	if !ok {
		return nil
	}
	defer release()
	if s.opts.VerifyBackup == nil {
		return s.failRunPhase(ctx, id, "backup_failed", "backup_unverified")
	}
	if err := s.opts.VerifyBackup(ctx, r.ActiveRun.BackupReceipt); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return s.failRunPhase(ctx, id, "backup_failed", "backup_unverified")
	}
	now := s.now()
	_, err = s.change(ctx, func(r *record, _ *sqlx.Tx) error {
		run := r.ActiveRun
		if run == nil || run.ID != id || run.State != stateRunning || run.Phase != phaseVerifyingBackup {
			return nil
		}
		completed := now
		run.Backup.Verified = true
		run.Backup.State = backupStateVerified
		run.Backup.CompletedAt = &completed
		run.Backup.Error = ""
		run.Cleanup.State = stateRunning
		run.Phase = phaseRemoving
		run.UpdatedAt = now
		return nil
	})
	if err != nil {
		return err
	}
	return s.removeRunPageWithLease(ctx, id, true)
}

func scheduledRunIncomplete(run *Run) (string, bool) {
	if run.ScheduleTarget == "" {
		return "", false
	}
	return scheduledCoverageIncomplete(run)
}

func manifestMatchesRun(manifest *Manifest, run *Run) bool {
	return manifest.Generation == run.Generation &&
		manifest.Digest == run.ManifestDigest &&
		manifest.SelectionDigest == run.Selection.Digest
}

func (s *Service) applyCleanupPage(
	ctx context.Context,
	r *record,
	tx *sqlx.Tx,
	run *Run,
	manifest *Manifest,
	page *ManifestPage,
	cutoff time.Time,
	now time.Time,
	applyErr *error,
	changedIDs *[]string,
	historyCleanup *bool,
) error {
	approved := ApprovedPage{
		PreviewID: run.PreviewID, ManifestDigest: run.ManifestDigest,
		PageIndex: run.PageIndex, PageDigest: page.Digest, Category: page.Category,
		SelectionDigest: run.Selection.Digest, Scope: run.Selection.Scope,
		Cutoff: cutoff, Generation: run.Generation,
		Now: now, RunID: run.ID,
		RuleSetVersion: run.Selection.RuleSetVersion, Items: page.Items,
	}
	result, err := s.opts.Candidates.ApplyPage(ctx, tx, approved)
	if err != nil {
		*applyErr = err
		return err
	}
	if len(result.ChangedMessageIDs) > 0 {
		*changedIDs = append(*changedIDs, result.ChangedMessageIDs...)
	}
	if result.HistoryCleanup {
		*historyCleanup = true
	}
	mergeRunPageResult(run, page.Items, result, now)
	run.VerifiedChain = page.ChainDigest
	if run.PageIndex >= manifest.PageCount {
		if run.VerifiedChain != manifest.Digest {
			finalizeRunInRecord(ctx, r, tx, run, stateFailed, "manifest_invalid", "manifest_invalid", now, nil)
			return nil
		}
		s.finishCleanupPages(run, now)
	}
	return nil
}

func mergeRunPageResult(run *Run, pageItems []CandidateItem, result ApplyResult, now time.Time) {
	if run.Skipped == nil {
		run.Skipped = map[string]int64{}
	}
	for reason, count := range result.Skipped {
		run.Skipped[reason] += count
	}
	if result.Applied < len(pageItems) && len(result.Skipped) == 0 {
		run.Skipped["changed"] += int64(len(pageItems) - result.Applied)
	}
	run.AppliedRows += int64(result.Applied)
	run.AppliedBytes += result.Bytes
	run.PageIndex++
	run.UpdatedAt = now
	run.Cleanup.State = stateRunning
	run.Cleanup.AppliedRows = run.AppliedRows
	run.Cleanup.RemovedBytes = run.AppliedBytes
	run.Cleanup.PagesCommitted = run.PageIndex
	run.Cleanup.Skipped = cloneCounts(run.Skipped)
}

func (s *Service) finishCleanupPages(run *Run, now time.Time) {
	run.Cleanup.State = stateSucceeded
	run.Cleanup.Error = ""
	run.UpdatedAt = now
	if run.ShrinkRequested {
		run.Phase = phaseShrinking
		run.Shrink = ShrinkResult{Requested: true, State: statePending}
		return
	}
	run.Phase = phaseFinalizing
}

func cutoffForCategory(selection NormalizedSelection, category string) time.Time {
	for _, resolved := range selection.Categories {
		if resolved.ID == category && resolved.Enabled {
			return resolved.Cutoff
		}
	}
	return time.Time{}
}

func (s *Service) finishRunSucceeded(ctx context.Context, id string) error {
	return s.finalizeActiveRun(ctx, id, stateSucceeded, "complete", "", func(run *Run, now time.Time) {
		run.Cleanup.State = stateSucceeded
		run.Cleanup.Error = ""
		if !run.ShrinkRequested {
			run.Shrink.State = stateNotRequested
		}
	})
}

func (s *Service) finishRunCancelled(ctx context.Context, id string, now time.Time) error {
	return s.finalizeActiveRun(ctx, id, stateCancelled, stateCancelled, stateCancelled, func(run *Run, _ time.Time) {
		if run.Cleanup.State != stateSucceeded {
			run.Cleanup.State = stateCancelled
		}
		if run.Backup.State == statePending || run.Backup.State == backupStateVerifying {
			run.Backup.State = stateCancelled
		}
		if run.Shrink.State == statePending {
			run.Shrink.State = stateCancelled
		}
	})
}

func (s *Service) finalizeActiveRun(
	ctx context.Context,
	id, state, phase, code string,
	mutate func(*Run, time.Time),
) error {
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return err
	}
	if r.ActiveRun == nil || r.ActiveRun.ID != id || r.ActiveRun.State != stateRunning {
		return nil
	}
	now := s.now()
	after, _ := s.measureVolumes(ctx)
	_, err = s.changeAndInvalidateStorage(ctx, func(r *record, tx *sqlx.Tx) error {
		run := r.ActiveRun
		if run == nil || run.ID != id || run.State != stateRunning {
			return nil
		}
		if mutate != nil {
			mutate(run, now)
		}
		finalState, finalPhase, finalCode := state, phase, code
		if state == stateSucceeded && run.CancelRequested && run.Phase != phaseShrinking {
			finalState, finalPhase, finalCode = stateCancelled, stateCancelled, stateCancelled
			if run.Backup.State == statePending || run.Backup.State == backupStateVerifying {
				run.Backup.State = stateCancelled
			}
			if run.Shrink.State == statePending {
				run.Shrink.State = stateCancelled
			}
		}
		finalizeRunInRecord(ctx, r, tx, run, finalState, finalPhase, finalCode, now, &after)
		return nil
	})
	return err
}

func (s *Service) failRunPhase(ctx context.Context, id, phase, code string) error {
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return err
	}
	if r.ActiveRun == nil || r.ActiveRun.ID != id || r.ActiveRun.State != stateRunning {
		return nil
	}
	now := s.now()
	after, _ := s.measureVolumes(ctx)
	_, err = s.changeAndInvalidateStorage(ctx, func(r *record, tx *sqlx.Tx) error {
		run := r.ActiveRun
		if run == nil || run.ID != id || run.State != stateRunning {
			return nil
		}
		applyRunFailureDetails(run, phase, code, now)
		finalizeRunInRecord(ctx, r, tx, run, stateFailed, phase, code, now, &after)
		return nil
	})
	return err
}

func applyRunFailureDetails(run *Run, phase, code string, now time.Time) {
	switch phase {
	case "backup_failed":
		run.Backup.State = stateFailed
		run.Backup.Verified = false
		run.Backup.Error = code
		if run.AppliedRows == 0 {
			run.Cleanup.State = "not_started"
		}
	case "cleanup_failed":
		run.Cleanup.State = stateFailed
		run.Cleanup.Error = code
	case "shrink_failed":
		run.Shrink.State = stateFailed
		run.Shrink.Error = code
		run.Shrink.FinishedAt = &now
		run.Cleanup.State = stateSucceeded
	}
}

func finalizeRunInRecord(
	ctx context.Context,
	r *record,
	tx *sqlx.Tx,
	run *Run,
	state, phase, code string,
	now time.Time,
	after *volumeMeasure,
) {
	run.State = state
	run.Phase = phase
	run.Error = code
	run.FinishedAt = &now
	run.UpdatedAt = now
	run.CancelAllowed = false
	run.CancelRequested = false
	if run.Cleanup.Skipped == nil {
		run.Cleanup.Skipped = cloneCounts(run.Skipped)
	}
	if state == stateFailed && run.Cleanup.State == stateRunning {
		run.Cleanup.State = stateFailed
		run.Cleanup.Error = code
	}
	if run.Cleanup.State == statePending && run.AppliedRows == 0 && state == stateFailed {
		run.Cleanup.State = "not_started"
	}
	if run.Shrink.State == "" {
		run.Shrink.State = stateNotRequested
	}
	if after != nil && run.BeforeMeasurement != nil {
		run.Measurements = buildRunMeasurements(run.BeforeMeasurement, after)
	}
	updateScheduleRunOutcome(r, run, state, phase, code)
	view := runView(run)
	r.LastRun = run
	r.ActiveRun = nil
	if len(r.RunHistory) >= 5 {
		r.RunHistory = append(r.RunHistory[1:], view)
	} else {
		r.RunHistory = append(r.RunHistory, view)
	}
	disposeManifestTx(ctx, r, tx, run.PreviewID)
}

func cloneInt64(value *int64) *int64 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func buildRunMeasurements(before *volumeMeasure, after *volumeMeasure) RunMeasurements {
	out := RunMeasurements{}
	if before == nil || after == nil {
		out.Reason = "measurement_unavailable"
		return out
	}
	out.Database = RangeMeasurement{Before: cloneInt64(before.Database), After: cloneInt64(after.Database)}
	out.WAL = RangeMeasurement{Before: cloneInt64(before.WAL), After: cloneInt64(after.WAL)}
	out.Backups = RangeMeasurement{Before: cloneInt64(before.Backups), After: cloneInt64(after.Backups)}
	out.Recovery = RangeMeasurement{Before: cloneInt64(before.Recovery), After: cloneInt64(after.Recovery)}
	out.DiskFree = RangeMeasurement{Before: cloneInt64(before.DiskFree), After: cloneInt64(after.DiskFree)}
	if before.Database != nil && after.Database != nil {
		delta := *after.Database - *before.Database
		out.DatabaseDelta = &delta
	}
	out.Available = before.Measured && after.Measured
	if before.Reason != "" {
		out.Reason = before.Reason
	} else if after.Reason != "" {
		out.Reason = after.Reason
	}
	beforeTotal, beforeOK := volumeTotal(before)
	afterTotal, afterOK := volumeTotal(after)
	if beforeOK && afterOK {
		delta := afterTotal - beforeTotal
		out.NetDiskDelta = &delta
	} else if out.Reason == "" {
		out.Reason = "incomplete_measurement"
	}
	return out
}

func volumeTotal(measure *volumeMeasure) (int64, bool) {
	if measure == nil || measure.Database == nil || measure.WAL == nil ||
		measure.Backups == nil || measure.Recovery == nil {
		return 0, false
	}
	return *measure.Database + *measure.WAL + *measure.Backups + *measure.Recovery, true
}

func (s *Service) backupRequirement(ctx context.Context, before volumeMeasure) (int64, error) {
	if s.opts.BackupRequirement != nil {
		return s.opts.BackupRequirement(ctx)
	}
	if before.Database == nil {
		return 0, errors.New("database_size_unknown")
	}
	wal := int64(0)
	if before.WAL != nil {
		wal = *before.WAL
	}
	return *before.Database + wal + *before.Database/4 + 4<<20, nil
}

// preparationRequirement is the space a backup needs, including a second copy
// of the content it packs from source repositories.
func (s *Service) preparationRequirement(ctx context.Context, before volumeMeasure) (int64, error) {
	requirement, err := s.backupRequirement(ctx, before)
	if err != nil || s.opts.BackupContentBytes == nil {
		return requirement, err
	}
	content, err := s.opts.BackupContentBytes(ctx)
	if err != nil {
		return 0, err
	}
	return requirement + 2*content, nil
}

func (s *Service) availableSpace() (int64, error) {
	if s.opts.FreeSpace != nil {
		path := s.opts.DatabasePath
		if path == "" {
			path = "."
		}
		return s.opts.FreeSpace(path)
	}
	if s.opts.DatabasePath == "" {
		return 0, errors.New("database_path_unknown")
	}
	return defaultFreeSpace(filepath.Dir(s.opts.DatabasePath))
}

func (s *Service) measureVolumes(ctx context.Context) (volumeMeasure, error) {
	if s.opts.MeasureVolumes != nil {
		measured, err := s.opts.MeasureVolumes(ctx)
		if err != nil {
			return volumeMeasure{Reason: "measurement_failed"}, nil
		}
		return volumeMeasure{
			Database: cloneInt64(measured.Database), WAL: cloneInt64(measured.WAL),
			Backups: cloneInt64(measured.Backups), Recovery: cloneInt64(measured.Recovery),
			DiskFree: cloneInt64(measured.DiskFree), Measured: measured.Measured, Reason: measured.Reason,
		}, nil
	}
	return s.measureVolumesFromDisk(ctx)
}
