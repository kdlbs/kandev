package cleanup

import (
	"context"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/system/maintenance"
)

func (s *Service) removeRunPage(ctx context.Context, id string) error {
	release, ok := maintenance.ForPool(s.pool).TryAcquire()
	if !ok {
		return nil
	}
	defer release()
	return s.removeRunPageWithLease(ctx, id, false)
}

func (s *Service) removeRunPageWithLease(ctx context.Context, id string, verified bool) error {
	if !verified {
		active, err := s.resumeRemovalPrecheck(ctx, id)
		if err != nil || !active {
			return err
		}
	}
	now := s.now()
	var applyErr error
	var changedIDs []string
	var historyCleanup bool
	_, err := s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		run := r.ActiveRun
		if run == nil || run.ID != id || run.State != stateRunning || run.Phase != phaseRemoving || run.CancelRequested {
			return nil
		}
		return s.removeRunPageTx(ctx, r, tx, run, now, &applyErr, &changedIDs, &historyCleanup)
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		if applyErr != nil {
			return s.failRunPhase(ctx, id, "cleanup_failed", "cleanup_failed")
		}
		return err
	}
	s.publishRunPageChanges(ctx, changedIDs, historyCleanup)
	return nil
}

func (s *Service) resumeRemovalPrecheck(ctx context.Context, id string) (bool, error) {
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return false, err
	}
	run := r.ActiveRun
	if run == nil || run.ID != id || run.State != stateRunning || run.Phase != phaseRemoving {
		return false, nil
	}
	if run.BackupChoice != backupChoiceBackup || run.BackupTrusted || run.Cleanup.PagesCommitted > 0 {
		return !run.CancelRequested, nil
	}
	return s.verifyResumedRunBackup(ctx, id, run)
}

func (s *Service) verifyResumedRunBackup(ctx context.Context, id string, run *Run) (bool, error) {
	if !run.Backup.Verified {
		return false, s.failRunPhase(ctx, id, "backup_failed", "backup_unverified")
	}
	if s.opts.VerifyBackup == nil {
		return false, s.failRunPhase(ctx, id, "backup_failed", "backup_unverified")
	}
	if err := s.opts.VerifyBackup(ctx, run.BackupReceipt); err != nil {
		if ctx.Err() != nil {
			return false, nil
		}
		return false, s.failRunPhase(ctx, id, "backup_failed", "backup_unverified")
	}
	return true, nil
}

func (s *Service) publishRunPageChanges(ctx context.Context, changedIDs []string, historyCleanup bool) {
	if len(changedIDs) > 0 && s.opts.Changed != nil {
		s.opts.Changed(ctx, changedIDs)
	}
	if historyCleanup && s.opts.HistoryCleanup != nil {
		if cleanupErr := s.opts.HistoryCleanup(ctx); cleanupErr != nil {
			s.logFailure(ctx, "database cleanup history archive cleanup failed", cleanupErr)
		}
	}
}

func (s *Service) removeRunPageTx(
	ctx context.Context,
	r *record,
	tx *sqlx.Tx,
	run *Run,
	now time.Time,
	applyErr *error,
	changedIDs *[]string,
	historyCleanup *bool,
) error {
	if !scheduleRunValid(r, run) {
		finalizeRunInRecord(ctx, r, tx, run, stateFailed, "schedule_changed", "schedule_changed", now, nil)
		return nil
	}
	if reason, incomplete := scheduledRunIncomplete(run); incomplete {
		finalizeRunInRecord(ctx, r, tx, run, stateFailed, "scan_incomplete", reason, now, nil)
		return nil
	}
	if run.Generation != s.currentGeneration() {
		finalizeRunInRecord(ctx, r, tx, run, stateFailed, errorCodeDatabaseChanged, errorCodeDatabaseChanged, now, nil)
		return nil
	}
	manifest, err := readManifestHeaderTx(ctx, tx, run.PreviewID)
	if err != nil || !manifestMatchesRun(manifest, run) {
		finalizeRunInRecord(ctx, r, tx, run, stateFailed, "manifest_invalid", "manifest_invalid", now, nil)
		return nil
	}
	if run.PageIndex >= manifest.PageCount {
		s.finishCleanupPages(run, now)
		return nil
	}
	page, err := readManifestPageTx(ctx, tx, run.PreviewID, run.PageIndex)
	if err != nil || page.ChainDigest != manifestChainDigest(run.VerifiedChain, page.Digest) {
		finalizeRunInRecord(ctx, r, tx, run, stateFailed, "manifest_invalid", "manifest_invalid", now, nil)
		return nil
	}
	cutoff := cutoffForCategory(run.Selection, page.Category)
	if cutoff.IsZero() {
		finalizeRunInRecord(ctx, r, tx, run, stateFailed, "manifest_invalid", "manifest_invalid", now, nil)
		return nil
	}
	return s.applyCleanupPage(ctx, r, tx, run, manifest, page, cutoff, now, applyErr, changedIDs, historyCleanup)
}
