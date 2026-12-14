package dataretention

import (
	"context"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/system/maintenance"
)

var (
	errMaintenanceBusy = errors.New("maintenance_busy")
	// errBackupVerificationFailed keeps its own failure code when retries run
	// out, so a backup problem is not reported as a scan failure.
	errBackupVerificationFailed = errors.New("backup_verification_failed")
)

// stepCleanup runs one mutating batch under the shared maintenance admission, so
// a pass defers while backup, restore, reset, compaction, or the tool payload
// retention pass owns the writer.
func (s *Service) stepCleanup(ctx context.Context, id string) error {
	release, ok := maintenance.ForPool(s.pool).TryAcquire()
	if !ok {
		return errMaintenanceBusy
	}
	defer release()
	before, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return err
	}
	if !activeOperation(&before, id) {
		return nil
	}
	if !approved(&before) {
		return errors.New("preparation_required")
	}
	handled, err := s.prepareFirstBatch(ctx, before)
	if err != nil || handled {
		return err
	}
	var changed []string
	_, err = s.change(ctx, func(r *record, tx *sqlx.Tx) error {
		if !activeOperation(r, id) {
			return nil
		}
		if !approved(r) || r.Policy.Revision != r.Progress.Revision {
			return errors.New("conflict")
		}
		var scanErr error
		changed, scanErr = s.scanBatch(ctx, tx, r, true)
		if scanErr != nil {
			return scanErr
		}
		if r.Operation.State != stateRunning {
			scheduleNextPass(r, s.opts.Now())
		}
		return nil
	})
	if err == nil && len(changed) > 0 {
		s.notifyChanged(ctx, changed)
	}
	return err
}

// prepareFirstBatch verifies the approved backup receipt before the first
// mutation and reports whether the batch found nothing to do. An empty batch
// must not repeatedly verify a multi-gigabyte backup, so the receipt is only
// consulted once a row is actually about to change.
func (s *Service) prepareFirstBatch(ctx context.Context, r record) (bool, error) {
	if r.FirstMutation || r.Preparation.Choice != choiceBackup {
		return false, nil
	}
	r.Operation = r.Operation.clone()
	_, eligibleBefore := r.Operation.totals()
	if _, err := s.scanBatch(ctx, s.pool.Reader(), &r, false); err != nil {
		return false, err
	}
	_, eligibleAfter := r.Operation.totals()
	if eligibleAfter == eligibleBefore {
		return true, s.storeScanProgress(ctx, r)
	}
	return false, s.checkReceipt(ctx, r)
}

func (s *Service) checkReceipt(ctx context.Context, r record) error {
	if r.FirstMutation || r.Preparation.Choice != choiceBackup {
		return nil
	}
	if s.opts.VerifyBackup == nil {
		return errors.New("backup_unavailable")
	}
	if err := s.opts.VerifyBackup(ctx, r.Receipt); err != nil {
		if !errors.Is(err, context.Canceled) {
			s.logFailure(ctx, "archived data retention backup verification failed", err)
		}
		return errBackupVerificationFailed
	}
	return nil
}
