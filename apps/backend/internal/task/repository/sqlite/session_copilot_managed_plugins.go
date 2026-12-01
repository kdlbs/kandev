package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
)

// RecordTaskSessionCopilotManagedPluginsWarning commits the first observed
// Copilot managed-plugin refresh warning on the session. The conditional write
// keeps the earliest value when retries or concurrent deliveries race.
func (r *Repository) RecordTaskSessionCopilotManagedPluginsWarning(
	ctx context.Context,
	sessionID string,
	at time.Time,
) (time.Time, bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return time.Time{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	updated, err := recordTaskSessionCopilotManagedPluginsWarningTx(ctx, tx, r.db.Rebind, sessionID, at)
	if err != nil {
		return time.Time{}, false, err
	}
	var stored sql.NullTime
	if err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT copilot_managed_plugins_warning_at FROM task_sessions WHERE id = ?`), sessionID).Scan(&stored); err != nil {
		if err == sql.ErrNoRows {
			return time.Time{}, false, fmt.Errorf("%w: %s", models.ErrTaskSessionNotFound, sessionID)
		}
		return time.Time{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return time.Time{}, false, err
	}
	if !stored.Valid {
		return time.Time{}, false, fmt.Errorf("%w: %s", models.ErrTaskSessionNotFound, sessionID)
	}
	return stored.Time.UTC(), updated, nil
}

func recordTaskSessionCopilotManagedPluginsWarningTx(
	ctx context.Context,
	tx *sqlx.Tx,
	rebind func(string) string,
	sessionID string,
	at time.Time,
) (bool, error) {
	if sessionID == "" {
		return false, fmt.Errorf("%w: empty session id", models.ErrTaskSessionNotFound)
	}
	result, err := tx.ExecContext(ctx, rebind(`
		UPDATE task_sessions
		SET copilot_managed_plugins_warning_at = ?
		WHERE id = ? AND copilot_managed_plugins_warning_at IS NULL`), at.UTC(), sessionID)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}
