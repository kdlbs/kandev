package sqlite

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// ErrCleanupSnapshotEligibilityBudget means a cleanup job's eligibility could
// not be decided within the statement budget. The caller keeps the job.
var ErrCleanupSnapshotEligibilityBudget = errors.New("cleanup snapshot eligibility budget exceeded")

// archivedRetentionBudget bounds every statement of an archived data retention
// pass, so an unbounded read cannot stall the pass while it holds the writer.
const archivedRetentionBudget = 200 * time.Millisecond

// archivedRetentionDriver is the only engine archived data retention measures.
const archivedRetentionDriver = "sqlite3"

type archivedRetentionQueryer interface {
	sqlx.QueryerContext
	Rebind(string) string
}

func archivedRetentionStatement(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, archivedRetentionBudget)
}

// requireArchivedRetentionSQLite keeps the SQLite date comparisons below
// unreachable on any other engine, so another engine is refused rather than
// mis-measured.
func requireArchivedRetentionSQLite(driverName string) error {
	if driverName != archivedRetentionDriver {
		return errors.New("archived data retention requires SQLite")
	}
	return nil
}

// SucceededCleanupJobEligible reports whether a cleanup job may have its
// snapshot reduced. Only a terminal success with a readable completion time at
// or before the cutoff qualifies.
func SucceededCleanupJobEligible(ctx context.Context, q archivedRetentionQueryer, driverName, id string, cutoff time.Time) (bool, error) {
	if err := requireArchivedRetentionSQLite(driverName); err != nil {
		return false, err
	}
	var eligible bool
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	err := sqlx.GetContext(stmt, q, &eligible, q.Rebind(succeededCleanupJobEligibilitySQL), id, models.TaskResourceCleanupStateSucceeded, cutoff.UTC().Format(time.RFC3339Nano))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return false, fmt.Errorf("%w: %w", ErrCleanupSnapshotEligibilityBudget, err)
		}
		return false, err
	}
	return eligible, nil
}

// succeededCleanupJobEligibilitySQL pins the terminal state and a readable
// completion timestamp, so an in-flight or failed job is never reduced. A job is
// also kept while its task has any row the workspace protection inventory
// (retention.LoadForTask) still reads: that inventory re-derives the keep-files
// decision and the protected paths from every snapshot of such a task, so
// reducing one would silently drop the protection the user chose.
var succeededCleanupJobEligibilitySQL = `SELECT EXISTS(SELECT 1 FROM task_resource_cleanup_jobs j
 WHERE j.id=? AND j.state=?
 AND j.completed_at IS NOT NULL
 AND ` + sqliteRetentionTimestampAtOrBeforeCutoff("j.completed_at", "julianday(?)") + `
 AND NOT EXISTS(SELECT 1 FROM task_resource_cleanup_jobs p WHERE p.task_id=j.task_id
  AND (p.workspace_protection IN ('retain','unknown','unclassified')
  OR (p.workspace_protection='cleanup' AND p.state NOT IN ('succeeded','cancelled')))))`

// NextSucceededCleanupJobID returns a pre-existing succeeded job completed at
// or before the cutoff. The creation fence keeps later inserts outside the pass.
func NextSucceededCleanupJobID(ctx context.Context, q archivedRetentionQueryer, after, upper string, cutoff, startedAt time.Time) (string, error) {
	var id string
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	err := sqlx.GetContext(stmt, q, &id, q.Rebind(`SELECT j.id FROM task_resource_cleanup_jobs j
		 WHERE j.state=? AND j.id>? AND j.id<=? AND j.completed_at IS NOT NULL
		 AND `+sqliteRetentionTimestampAtOrBeforeCutoff("j.completed_at", "julianday(?)")+`
		 AND `+sqliteRetentionTimestampBeforeCutoff("j.created_at", "julianday(?)")+`
		 ORDER BY j.id LIMIT 1`),
		models.TaskResourceCleanupStateSucceeded, after, upper, cutoff.UTC().Format(time.RFC3339Nano), startedAt.UTC().Format(time.RFC3339Nano))
	return id, err
}

// SucceededCleanupUpperJobID captures the highest succeeded job id for a pass.
func SucceededCleanupUpperJobID(ctx context.Context, q archivedRetentionQueryer) (string, error) {
	var id string
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	err := sqlx.GetContext(stmt, q, &id, q.Rebind(`SELECT COALESCE(MAX(id),'') FROM task_resource_cleanup_jobs WHERE state=?`),
		models.TaskResourceCleanupStateSucceeded)
	return id, err
}

// CleanupJobSnapshotBytes reads only the stored snapshot length, so a caller can
// apply the oversize and byte-budget bounds before loading the body.
func CleanupJobSnapshotBytes(ctx context.Context, q archivedRetentionQueryer, id string) (int64, error) {
	var size int64
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	err := sqlx.GetContext(stmt, q, &size, q.Rebind(`SELECT COALESCE(LENGTH(CAST(resource_snapshot AS BLOB)),0)
	 FROM task_resource_cleanup_jobs WHERE id=?`), id)
	return size, err
}

// CleanupJobSnapshotBody reads the snapshot of a job already sized and admitted
// by the batch budget. A snapshot whose size changed since it was measured is
// not loaded and reports sql.ErrNoRows.
func CleanupJobSnapshotBody(ctx context.Context, q archivedRetentionQueryer, id string, size int64) (string, error) {
	var snapshot string
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	err := sqlx.GetContext(stmt, q, &snapshot, q.Rebind(`SELECT resource_snapshot FROM task_resource_cleanup_jobs
	 WHERE id=? AND COALESCE(LENGTH(CAST(resource_snapshot AS BLOB)),0)=?`), id, size)
	return snapshot, err
}

// WriteReducedCleanupSnapshot replaces a succeeded job's snapshot only while it
// still holds the value the reduction was computed from, so a job that left the
// succeeded state or was rewritten keeps its snapshot.
func WriteReducedCleanupSnapshot(ctx context.Context, tx *sqlx.Tx, id, expected, replacement string) error {
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	result, err := tx.ExecContext(stmt, tx.Rebind(`UPDATE task_resource_cleanup_jobs SET resource_snapshot=?
	 WHERE id=? AND state=? AND resource_snapshot=?`),
		replacement, id, models.TaskResourceCleanupStateSucceeded, expected)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return errors.New("cleanup_snapshot_conflict")
	}
	return nil
}
