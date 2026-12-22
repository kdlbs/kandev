package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/common/usagecorrection"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

func (r *Repository) usageCorrectionAdmissionTx(ctx context.Context, tx *sqlx.Tx, event *models.TaskUsageEvent) (string, error) {
	if event.TurnID == "" && event.ProviderTurnID == "" {
		return "", nil
	}
	var workspaceID string
	if err := tx.GetContext(ctx, &workspaceID, r.db.Rebind(`SELECT workspace_id FROM tasks WHERE id = ?`), event.TaskID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrTaskNotFound
		}
		return "", err
	}
	if dialect.IsPostgres(r.db.DriverName()) {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared(hashtextextended($1, 0))`, usagecorrection.AdmissionLockKey(workspaceID)); err != nil {
			return "", err
		}
	}
	rows, err := tx.QueryxContext(ctx, r.db.Rebind(`
		SELECT correction_id, payload FROM task_usage_corrections
		 WHERE workspace_id = ? AND undone_at IS NULL`), workspaceID)
	if err != nil {
		return "", err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, payload string
		if err := rows.Scan(&id, &payload); err != nil {
			return "", err
		}
		var entries []usagecorrection.Entry
		if err := json.Unmarshal([]byte(payload), &entries); err != nil {
			return "", err
		}
		for _, entry := range entries {
			if repairCoversUsage(entry, event) {
				return id, nil
			}
		}
	}
	return "", rows.Err()
}

func repairCoversUsage(entry usagecorrection.Entry, event *models.TaskUsageEvent) bool {
	if entry.Kind != correctionKindAdd {
		return false
	}
	if entry.ProviderTurnID == "" {
		return entry.TurnID != "" && entry.SessionID == event.SessionID && entry.TurnID == event.TurnID
	}
	if entry.Provider != event.Provider || entry.ProviderThreadID != event.ProviderThreadID || entry.ProviderTurnID != event.ProviderTurnID {
		return false
	}
	return entry.MeasurementSource != nativeResponseSource || event.MeasurementSource != nativeResponseSource ||
		entry.ProviderResponseID == event.ProviderResponseID
}
