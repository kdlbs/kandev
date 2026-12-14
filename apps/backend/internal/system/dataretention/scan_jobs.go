package dataretention

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
)

func captureJobUpper(ctx context.Context, q queryerContextWithRebind, p *progress) error {
	upper, err := tasksqlite.SucceededCleanupUpperJobID(ctx, q)
	if err != nil {
		return err
	}
	p.UpperJob = upper
	return nil
}

// scanJobBatch reduces succeeded cleanup-job snapshots until the batch is full
// or no job remains below the captured upper cursor.
func (s *Service) scanJobBatch(ctx context.Context, q queryerContextWithRebind, r *record, b *batch) (done, complete bool, err error) {
	p := &r.Progress
	cutoff := r.Operation.Cutoffs[TargetCleanupSnapshots]
	for !b.full() {
		if p.Job == "" {
			id, err := tasksqlite.NextSucceededCleanupJobID(ctx, q, p.JobAfter, p.UpperJob, cutoff, r.Operation.StartedAt)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return false, false, err
			}
			if err != nil || id == "" {
				return true, true, nil
			}
			p.Job = id
		}
		deferred, err := s.reduceCleanupJob(ctx, q, r, b)
		if err != nil {
			return false, false, err
		}
		if deferred {
			return false, false, nil
		}
	}
	return false, false, nil
}

// reduceCleanupJob keeps only the archive source evidence of the current job
// and reports whether the job was deferred to the next batch by the byte budget.
func (s *Service) reduceCleanupJob(ctx context.Context, q queryerContextWithRebind, r *record, b *batch) (bool, error) {
	jobID := r.Progress.Job
	result := r.Operation.result(TargetCleanupSnapshots)
	size, err := tasksqlite.CleanupJobSnapshotBytes(ctx, q, jobID)
	if errors.Is(err, sql.ErrNoRows) {
		skipChangedCleanupJob(r, b)
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if size > models.ToolPayloadMaxBytes {
		// Only the length was read; an oversize snapshot is never loaded.
		b.rows++
		result.Rows++
		result.TotalBytes += size
		result.Oversized++
		result.Skipped[skipOversize]++
		finishCleanupJob(&r.Progress)
		return false, nil
	}
	if !b.admits(size) {
		return true, nil
	}
	// The row is charged to the batch before the body is fetched, so a timeout
	// or an ineligible row cannot grow the batch.
	b.rows++
	b.bytes += size
	result.Rows++
	result.TotalBytes += size
	finishCleanupJob(&r.Progress)
	return false, s.reduceCleanupSnapshot(ctx, q, r, b, jobID, size)
}

func (s *Service) reduceCleanupSnapshot(ctx context.Context, q queryerContextWithRebind, r *record, b *batch, jobID string, size int64) error {
	result := r.Operation.result(TargetCleanupSnapshots)
	snapshot, err := tasksqlite.CleanupJobSnapshotBody(ctx, q, jobID, size)
	if errors.Is(err, sql.ErrNoRows) {
		result.Skipped[skipChanged]++
		return nil
	}
	if err != nil {
		return err
	}
	return s.reduceCleanupJobSnapshot(ctx, q, r, b, jobID, snapshot, result)
}

func (s *Service) reduceCleanupJobSnapshot(
	ctx context.Context,
	q queryerContextWithRebind,
	r *record,
	b *batch,
	jobID, snapshot string,
	result *TargetResult,
) error {
	eligible, err := s.cleanupJobEligible(ctx, q, r, jobID)
	if err != nil || !eligible {
		return err
	}
	reduced, err := models.ReduceCleanupSnapshot(snapshot, jobID, r.Operation.StartedAt)
	if err != nil {
		return err
	}
	if reduced.Reason != "" {
		result.Skipped[reduced.Reason]++
		return nil
	}
	result.Eligible++
	if !b.mutate {
		result.Bytes += reduced.RemovedBytes
		return nil
	}
	tx, ok := q.(*sqlx.Tx)
	if !ok {
		return errWriterRequired
	}
	if err := tasksqlite.WriteReducedCleanupSnapshot(ctx, tx, jobID, snapshot, reduced.Snapshot); err != nil {
		return err
	}
	result.Bytes += reduced.RemovedBytes
	result.Reduced++
	r.FirstMutation = true
	return nil
}

func skipChangedCleanupJob(r *record, b *batch) {
	b.rows++
	result := r.Operation.result(TargetCleanupSnapshots)
	result.Rows++
	result.Skipped[skipChanged]++
	finishCleanupJob(&r.Progress)
}

// cleanupJobEligible decides whether a job may be reduced and records why it is
// kept. A budget timeout is a skip, not a failed batch.
func (s *Service) cleanupJobEligible(ctx context.Context, q queryerContextWithRebind, r *record, jobID string) (bool, error) {
	result := r.Operation.result(TargetCleanupSnapshots)
	eligible, err := tasksqlite.SucceededCleanupJobEligible(ctx, q, s.driverName(), jobID, r.Operation.Cutoffs[TargetCleanupSnapshots])
	if errors.Is(err, tasksqlite.ErrCleanupSnapshotEligibilityBudget) {
		result.Skipped[skipEligibilityBudget]++
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !eligible {
		result.Skipped[skipProtected]++
	}
	return eligible, nil
}

func finishCleanupJob(p *progress) {
	p.JobAfter = p.Job
	p.Job = ""
}
