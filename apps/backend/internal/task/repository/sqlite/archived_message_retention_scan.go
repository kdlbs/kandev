package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
)

// ErrArchivedTaskEligibilityBudget means no eligibility decision was made. The
// caller keeps the task and marks the pass partial rather than guessing.
var ErrArchivedTaskEligibilityBudget = errors.New("archived task eligibility budget exceeded")

// HistoryTaskEligible reports whether a task may have its message metadata
// reduced. A task is eligible when it is archived at or before the cutoff, or
// when its state is terminal and it satisfies the tool payload inactivity
// contract at the cutoff.
func HistoryTaskEligible(ctx context.Context, q sqlx.QueryerContext, driverName, taskID string, cutoff time.Time) (bool, error) {
	archived, err := ArchivedTaskEligible(ctx, q, driverName, taskID, cutoff)
	if err != nil {
		return false, err
	}
	if archived {
		return ArchivedTaskHasNoLiveWork(ctx, q, driverName, taskID)
	}
	terminal, err := terminalTaskState(ctx, q, taskID)
	if err != nil || !terminal {
		return false, err
	}
	return PayloadTaskEligible(ctx, q, taskID, cutoff)
}

// ArchivedTaskEligible reports whether a task is still archived at or before the
// cutoff at the moment of the call, so an unarchive before the write protects it.
func ArchivedTaskEligible(ctx context.Context, q sqlx.QueryerContext, driverName, taskID string, cutoff time.Time) (bool, error) {
	if err := requireArchivedRetentionSQLite(driverName); err != nil {
		return false, err
	}
	return budgetedEligibility(ctx, q, archivedTaskEligibilitySQL, taskID, cutoff.UTC().Format(time.RFC3339Nano))
}

// ArchivedTaskHasNoLiveWork keeps an archived task while a session, queued
// message, pending move, or unfinished run can still change its conversation.
func ArchivedTaskHasNoLiveWork(ctx context.Context, q sqlx.QueryerContext, driverName, taskID string) (bool, error) {
	if err := requireArchivedRetentionSQLite(driverName); err != nil {
		return false, err
	}
	return budgetedEligibility(ctx, q, archivedTaskNoLiveWorkSQL, taskID)
}

func terminalTaskState(ctx context.Context, q sqlx.QueryerContext, taskID string) (bool, error) {
	return budgetedEligibility(ctx, q, terminalTaskStateSQL, taskID)
}

func budgetedEligibility(ctx context.Context, q sqlx.QueryerContext, query string, args ...any) (bool, error) {
	var eligible bool
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	err := sqlx.GetContext(stmt, q, &eligible, query, args...)
	if errors.Is(err, context.DeadlineExceeded) {
		return false, fmt.Errorf("%w: %w", ErrArchivedTaskEligibilityBudget, err)
	}
	return eligible, err
}

// terminalTaskStateSQL is the finished-task gate. A quiescent but nonterminal
// task is not reduced through the finished path.
const terminalTaskStateSQL = `SELECT EXISTS(SELECT 1 FROM tasks
 WHERE id=? AND state IN ('COMPLETED','FAILED','CANCELLED'))`

// archivedTaskEligibilitySQL requires the task to still carry a recognized text
// archive timestamp at or before the cutoff.
var archivedTaskEligibilitySQL = `SELECT EXISTS(SELECT 1 FROM tasks t
 WHERE t.id=? AND t.archived_at IS NOT NULL
 AND ` + sqliteRetentionTimestampAtOrBeforeCutoff("t.archived_at", "julianday(?)") + `)`

// archivedTaskNoLiveWorkSQL mirrors the activity guards shared by tool payload
// retention. Archive age does not replace these live-work protections.
const archivedTaskNoLiveWorkSQL = `SELECT EXISTS(SELECT 1 FROM tasks t
 WHERE t.id=? AND COALESCE(t.queued_for_step_id,'')='' AND t.queued_at IS NULL
 AND NOT EXISTS(SELECT 1 FROM task_sessions s WHERE s.task_id=t.id
   AND (s.state NOT IN ('COMPLETED','FAILED','CANCELLED') OR s.state IS NULL))
 AND NOT EXISTS(SELECT 1 FROM queued_messages q WHERE q.task_id=t.id OR q.session_id IN
   (SELECT id FROM task_sessions WHERE task_id=t.id))
 AND NOT EXISTS(SELECT 1 FROM pending_moves p WHERE p.task_id=t.id OR p.session_id IN
   (SELECT id FROM task_sessions WHERE task_id=t.id))
 AND NOT EXISTS(SELECT 1 FROM runs r WHERE r.rowid IN (
   SELECT rowid FROM runs INDEXED BY idx_run_status_requested WHERE status NOT IN ('finished','failed','cancelled') OR status IS NULL)
   AND (CASE WHEN json_valid(r.payload) AND json_type(r.payload)='object' THEN
     COALESCE(json_extract(r.payload,'$.task_id')=t.id,0)
     OR (COALESCE(json_type(r.payload,'$.task_id')='text' AND json_extract(r.payload,'$.task_id')!='',0)=0 AND COALESCE(r.session_id,'')='')
     ELSE 1 END
     OR r.session_id IN (SELECT id FROM task_sessions WHERE task_id=t.id))))`

// ArchivedMessageRow is one candidate message with its stored metadata length,
// so a batch can be bounded before any body is fetched.
type ArchivedMessageRow struct {
	RowID      int64  `db:"row_id"`
	ID         string `db:"id"`
	TaskID     string `db:"task_id"`
	AuthorType string `db:"author_type"`
	Type       string `db:"type"`
	Bytes      int64  `db:"bytes"`
}

// NextHistoryTaskID returns the next archived or terminal task after the cursor,
// bounded by the captured upper cursor.
func NextHistoryTaskID(ctx context.Context, q sqlx.QueryerContext, after, upper string) (string, error) {
	var id string
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	err := sqlx.GetContext(stmt, q, &id, `SELECT id FROM tasks
	 WHERE (archived_at IS NOT NULL OR state IN ('COMPLETED','FAILED','CANCELLED'))
	 AND id>? AND id<=? ORDER BY id LIMIT 1`, after, upper)
	return id, err
}

// HistoryUpperTaskID captures the highest candidate task id for a pass.
func HistoryUpperTaskID(ctx context.Context, q sqlx.QueryerContext) (string, error) {
	var id string
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	err := sqlx.GetContext(stmt, q, &id, `SELECT COALESCE(MAX(id),'') FROM tasks
	 WHERE archived_at IS NOT NULL OR state IN ('COMPLETED','FAILED','CANCELLED')`)
	return id, err
}

// NextSessionID returns the next session of a task after the cursor.
func NextSessionID(ctx context.Context, q sqlx.QueryerContext, taskID, after string) (string, error) {
	var id string
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	err := sqlx.GetContext(stmt, q, &id, `SELECT id FROM task_sessions WHERE task_id=? AND id>? ORDER BY id LIMIT 1`, taskID, after)
	return id, err
}

// HistoryUpperMessageBoundary captures the highest message rowid and its stable
// id when a pass starts. The id detects SQLite reusing that rowid after deletion.
func HistoryUpperMessageBoundary(ctx context.Context, q sqlx.QueryerContext) (int64, string, error) {
	var boundary struct {
		RowID int64  `db:"row_id"`
		ID    string `db:"id"`
	}
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	err := sqlx.GetContext(stmt, q, &boundary, `SELECT rowid AS row_id, COALESCE(id,'') AS id
	 FROM task_session_messages ORDER BY rowid DESC LIMIT 1`)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", nil
	}
	if err != nil {
		return 0, "", err
	}
	return boundary.RowID, boundary.ID, nil
}

// HistoryMessageBoundaryMatches reports whether the captured upper message is
// still the same row. This check runs in every batch before its cursor is used.
func HistoryMessageBoundaryMatches(ctx context.Context, q sqlx.QueryerContext, rowID int64, id string) (bool, error) {
	var matches bool
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	err := sqlx.GetContext(stmt, q, &matches, `SELECT EXISTS(SELECT 1 FROM task_session_messages WHERE rowid=? AND COALESCE(id,'')=?)`, rowID, id)
	return matches, err
}

// SessionUpperMessageRowID captures a session's highest message rowid.
func SessionUpperMessageRowID(ctx context.Context, q sqlx.QueryerContext, sessionID string) (int64, error) {
	var rowID int64
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	err := sqlx.GetContext(stmt, q, &rowID, `SELECT COALESCE(MAX(rowid),0) FROM task_session_messages WHERE task_session_id=?`, sessionID)
	return rowID, err
}

// NextArchivedMessageRows lists the next page of one session's messages with
// their metadata lengths.
func NextArchivedMessageRows(ctx context.Context, q sqlx.QueryerContext, sessionID string, afterRowID, upperRowID int64, limit int) ([]ArchivedMessageRow, error) {
	rows := []ArchivedMessageRow{}
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	err := sqlx.SelectContext(stmt, q, &rows, `SELECT rowid AS row_id,id,COALESCE(task_id,'') AS task_id,COALESCE(author_type,'') AS author_type,type,
	 COALESCE(LENGTH(CAST(metadata AS BLOB)),0) AS bytes
	 FROM task_session_messages
	 WHERE task_session_id=? AND rowid>? AND rowid<=? ORDER BY rowid LIMIT ?`,
		sessionID, afterRowID, upperRowID, limit)
	return rows, err
}

// ArchivedMessageMetadata reads one message's metadata only while it still has
// the length the batch was charged for. A changed body reports sql.ErrNoRows.
func ArchivedMessageMetadata(ctx context.Context, q sqlx.QueryerContext, rowID int64, id string, size int64) (string, error) {
	var raw string
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	err := sqlx.GetContext(stmt, q, &raw, `SELECT COALESCE(metadata,'') FROM task_session_messages
	 WHERE rowid=? AND id=? AND COALESCE(LENGTH(CAST(metadata AS BLOB)),0)=?`, rowID, id, size)
	return raw, err
}

// WriteReducedMessageMetadata replaces a message's metadata only while it still
// holds the value the reduction was computed from, so a concurrent write wins.
func WriteReducedMessageMetadata(ctx context.Context, tx *sqlx.Tx, id, expected, replacement string) error {
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	result, err := tx.ExecContext(stmt, tx.Rebind(`UPDATE task_session_messages SET metadata=?
	 WHERE id=? AND metadata=?`), replacement, id, expected)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return errors.New("message_conflict")
	}
	return nil
}
