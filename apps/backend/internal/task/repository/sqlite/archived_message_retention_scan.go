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
	return historyTaskEligibleWithin(ctx, q, driverName, taskID, cutoff, payloadTaskEligibilityBudget)
}

func historyTaskEligibleWithin(ctx context.Context, q sqlx.QueryerContext, driverName, taskID string, cutoff time.Time, payloadBudget time.Duration) (bool, error) {
	archived, err := ArchivedTaskEligible(ctx, q, driverName, taskID, cutoff)
	if err != nil {
		return false, err
	}
	if archived {
		return budgetedEligibilityWithin(ctx, q, payloadTaskActivitySQL, payloadBudget, cutoff.UTC().Format(time.RFC3339Nano), taskID)
	}
	terminal, err := terminalTaskState(ctx, q, taskID)
	if err != nil || !terminal {
		return false, err
	}
	return payloadTaskEligibleWithin(ctx, q, taskID, cutoff, payloadBudget)
}

// ArchivedTaskEligible reports whether a task is still archived at or before the
// cutoff at the moment of the call, so an unarchive before the write protects it.
func ArchivedTaskEligible(ctx context.Context, q sqlx.QueryerContext, driverName, taskID string, cutoff time.Time) (bool, error) {
	if err := requireArchivedRetentionSQLite(driverName); err != nil {
		return false, err
	}
	return budgetedEligibility(ctx, q, archivedTaskEligibilitySQL, taskID, cutoff.UTC().Format(time.RFC3339Nano))
}

func terminalTaskState(ctx context.Context, q sqlx.QueryerContext, taskID string) (bool, error) {
	return budgetedEligibility(ctx, q, terminalTaskStateSQL, taskID)
}

func budgetedEligibility(ctx context.Context, q sqlx.QueryerContext, query string, args ...any) (bool, error) {
	return budgetedEligibilityWithin(ctx, q, query, archivedRetentionBudget, args...)
}

func budgetedEligibilityWithin(ctx context.Context, q sqlx.QueryerContext, query string, budget time.Duration, args ...any) (bool, error) {
	var eligible bool
	stmt, cancel := context.WithTimeout(ctx, budget)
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

// ArchivedMessageRow is one candidate message with its stored metadata length,
// so a batch can be bounded before any body is fetched.
type ArchivedMessageRow struct {
	RowID         int64  `db:"row_id"`
	ID            string `db:"id"`
	TaskID        string `db:"task_id"`
	AuthorType    string `db:"author_type"`
	Type          string `db:"type"`
	Bytes         int64  `db:"bytes"`
	PayloadDigest string `db:"payload_digest"`
	StoredBytes   int64  `db:"stored_bytes"`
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
func NextArchivedMessageRows(ctx context.Context, q sqlx.QueryerContext, sessionID string, afterRowID, upperRowID int64, startedAt time.Time, limit int) ([]ArchivedMessageRow, error) {
	rows := []ArchivedMessageRow{}
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	err := sqlx.SelectContext(stmt, q, &rows, `SELECT m.rowid AS row_id,m.id,COALESCE(m.task_id,'') AS task_id,COALESCE(m.author_type,'') AS author_type,m.type,
	 COALESCE(LENGTH(CAST(metadata AS BLOB)),0) AS bytes,
	 COALESCE(m.payload_digest,'') AS payload_digest,
	 COALESCE(p.compressed_size,0) AS stored_bytes
	 FROM task_session_messages m
	 LEFT JOIN task_message_payloads p ON p.digest = m.payload_digest
	 WHERE m.task_session_id=? AND m.rowid>? AND m.rowid<=?
	 AND `+sqliteRetentionTimestampBeforeCutoff("m.created_at", "julianday(?)")+`
	 ORDER BY m.rowid LIMIT ?`,
		sessionID, afterRowID, upperRowID, startedAt.UTC().Format(time.RFC3339Nano), limit)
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
// It also clears the payload reference and deletes the stored payload when no
// other message refers to it. The digest is empty for a message without one.
func WriteReducedMessageMetadata(ctx context.Context, tx *sqlx.Tx, id, expected, replacement, digest string) error {
	stmt, cancel := archivedRetentionStatement(ctx)
	defer cancel()
	result, err := tx.ExecContext(stmt, tx.Rebind(`UPDATE task_session_messages
		SET metadata=?, payload_digest='', payload_size=0
		WHERE id=? AND metadata=? AND COALESCE(payload_digest,'')=?`), replacement, id, expected, digest)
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
	if digest == "" {
		return nil
	}
	_, err = tx.ExecContext(stmt, tx.Rebind(`DELETE FROM task_message_payloads
		WHERE digest=? AND NOT EXISTS (
			SELECT 1 FROM task_session_messages m WHERE m.payload_digest = task_message_payloads.digest
		)`), digest)
	return err
}
