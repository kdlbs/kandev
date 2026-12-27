package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	maxStagedUsageWrites     = 4096
	maxStagedUsageWriteBytes = 16 << 20
)

// StageTaskUsageWrite persists one typed writer payload before the bus
// callback acknowledges admission. Capacity and byte caps fail explicitly so
// the producer can retry; duplicates are idempotent by pending_id.
func (r *Repository) StageTaskUsageWrite(
	ctx context.Context, pendingID, dedupeKey, taskID string, payload []byte, expiresAt time.Time,
) error {
	if pendingID == "" || len(payload) == 0 {
		return errors.New("staged usage write requires identity and payload")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	ownerQuery := `SELECT id FROM tasks WHERE id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "task-usage-staging-capacity"); err != nil {
			return err
		}
		ownerQuery += " FOR KEY SHARE"
	}
	var owner string
	if err := tx.GetContext(ctx, &owner, r.db.Rebind(ownerQuery), taskID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrTaskNotFound
		}
		return err
	}
	var existing int
	if err := tx.GetContext(ctx, &existing, r.db.Rebind(`SELECT COUNT(*) FROM task_usage_pending_writes WHERE pending_id = ?`), pendingID); err != nil {
		return err
	}
	if existing > 0 {
		return tx.Commit()
	}
	now := time.Now().UTC()
	var count int
	var totalBytes int64
	if err := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT COUNT(*), COALESCE(SUM(payload_bytes), 0)
		FROM task_usage_pending_writes WHERE expires_at > ?`), now).Scan(&count, &totalBytes); err != nil {
		return err
	}
	if count >= maxStagedUsageWrites || totalBytes+int64(len(payload)) > maxStagedUsageWriteBytes {
		return models.ErrTaskUsageWriteBackpressure
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_usage_pending_writes (
			pending_id, dedupe_key, task_id, payload, payload_bytes,
			attempts, reason, created_at, expires_at
		) VALUES (?, ?, ?, ?, ?, 0, 'staged', ?, ?)
		ON CONFLICT(pending_id) DO NOTHING
	`), pendingID, dedupeKey, taskID, string(payload), int64(len(payload)), now, expiresAt.UTC()); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) purgeTaskUsageWritesTx(ctx context.Context, tx *sqlx.Tx, taskID string) error {
	_, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM task_usage_pending_writes WHERE task_id = ?`), taskID)
	return err
}

// ListTaskUsagePendingWrites returns bounded staged writer payloads in FIFO
// order, including expired rows so the writer can account for their loss.
func (r *Repository) ListTaskUsagePendingWrites(ctx context.Context, limit int) ([]*models.TaskUsagePendingWrite, error) {
	if limit <= 0 || limit > 500 {
		limit = 256
	}
	rows, err := r.ro.QueryxContext(ctx, r.db.Rebind(`
		SELECT pending_id, dedupe_key, task_id, payload, payload_bytes,
		       attempts, reason, created_at, expires_at
		  FROM task_usage_pending_writes
		 ORDER BY created_at ASC, pending_id ASC LIMIT ?
	`), limit)
	if err != nil {
		if isMissingTableOrColumnError(err) {
			return nil, nil
		}
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]*models.TaskUsagePendingWrite, 0)
	for rows.Next() {
		var item models.TaskUsagePendingWrite
		if err := rows.Scan(&item.PendingID, &item.DedupeKey, &item.TaskID, &item.Payload,
			&item.PayloadBytes, &item.Attempts, &item.Reason, &item.CreatedAt, &item.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, &item)
	}
	return out, rows.Err()
}

// MarkTaskUsagePendingWriteAttempt increments the bounded retry counter.
func (r *Repository) MarkTaskUsagePendingWriteAttempt(ctx context.Context, pendingID string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`UPDATE task_usage_pending_writes
		SET attempts = attempts + 1 WHERE pending_id = ?`), pendingID)
	return err
}

// DeleteTaskUsagePendingWrite removes a terminal or expired staged payload.
func (r *Repository) DeleteTaskUsagePendingWrite(ctx context.Context, pendingID string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`DELETE FROM task_usage_pending_writes WHERE pending_id = ?`), pendingID)
	return err
}
