package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// SetExecutorRunningWorkspaceSlotKeysIfCurrent fences auth reconstruction with
// durable required-key provenance without changing lifecycle state or secret choices.
func (r *Repository) SetExecutorRunningWorkspaceSlotKeysIfCurrent(ctx context.Context, sessionID, executionID string, expectedUpdatedAt time.Time, keys []string) (time.Time, error) {
	if sessionID == "" || executionID == "" || expectedUpdatedAt.IsZero() {
		return time.Time{}, models.ErrExecutionRotated
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return time.Time{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), sessionID); err != nil {
		return time.Time{}, err
	}
	if err := r.ensureExecutorRunningAvailableTx(ctx, tx, sessionID); err != nil {
		return time.Time{}, err
	}
	encoded, err := r.workspaceSlotMetadataForUpdateTx(ctx, tx, sessionID, executionID, expectedUpdatedAt, keys)
	if err != nil {
		return time.Time{}, err
	}
	now := time.Now().UTC()
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE executors_running SET metadata=?,updated_at=? WHERE session_id=? AND agent_execution_id=? AND updated_at=?`), string(encoded), now, sessionID, executionID, expectedUpdatedAt)
	if err != nil {
		return time.Time{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return time.Time{}, err
	}
	if changed != 1 {
		return time.Time{}, models.ErrExecutionRotated
	}
	var committed time.Time
	if err := tx.QueryRowContext(ctx, tx.Rebind(`SELECT updated_at FROM executors_running WHERE session_id=?`), sessionID).Scan(&committed); err != nil {
		return time.Time{}, err
	}
	if err := tx.Commit(); err != nil {
		return time.Time{}, err
	}
	return committed, nil
}

func (r *Repository) workspaceSlotMetadataForUpdateTx(ctx context.Context, tx *sqlx.Tx, sessionID, executionID string, expectedUpdatedAt time.Time, keys []string) ([]byte, error) {
	query := `SELECT COALESCE(metadata,'{}') FROM executors_running WHERE session_id=? AND agent_execution_id=? AND updated_at=?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += forUpdateClause
	}
	var stored string
	if err := tx.QueryRowContext(ctx, tx.Rebind(query), sessionID, executionID, expectedUpdatedAt).Scan(&stored); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, models.ErrExecutionRotated
		}
		return nil, err
	}
	metadata := make(map[string]interface{})
	if err := json.Unmarshal([]byte(stored), &metadata); err != nil {
		return nil, err
	}
	metadata, err := unionWorkspaceSlotKeys(metadata, keys)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return nil, err
	}
	return encoded, nil
}

func unionWorkspaceSlotKeys(metadata map[string]interface{}, keys []string) (map[string]interface{}, error) {
	if metadata == nil {
		metadata = make(map[string]interface{})
	}
	if raw, exists := metadata[models.RequiredWorkspaceProfileEnvKeys]; exists {
		encoded, ok := raw.(string)
		if !ok {
			return nil, errors.New("invalid required workspace input provenance")
		}
		var prior []string
		if err := json.Unmarshal([]byte(encoded), &prior); err != nil {
			return nil, err
		}
		keys = append(append([]string(nil), keys...), prior...)
	}
	unique := make(map[string]bool)
	for _, key := range keys {
		if key == "" {
			return nil, errors.New("invalid required workspace input key")
		}
		unique[key] = true
	}
	names := make([]string, 0, len(unique))
	for key := range unique {
		names = append(names, key)
	}
	sort.Strings(names)
	encoded, err := json.Marshal(names)
	if err != nil {
		return nil, err
	}
	metadata[models.RequiredWorkspaceProfileEnvKeys] = string(encoded)
	return metadata, nil
}

// Same-execution snapshots cannot erase a fence committed during reconstruction.
func (r *Repository) retainWorkspaceSlotKeysTx(ctx context.Context, tx *sqlx.Tx, running *models.ExecutorRunning, candidate string) (string, error) {
	var stored string
	err := tx.QueryRowContext(ctx, tx.Rebind(`SELECT COALESCE(metadata,'{}') FROM executors_running WHERE session_id=? AND agent_execution_id=?`), running.SessionID, running.AgentExecutionID).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return candidate, nil
	}
	if err != nil {
		return "", err
	}
	var prior, next map[string]interface{}
	if err := json.Unmarshal([]byte(stored), &prior); err != nil {
		return "", err
	}
	if _, exists := prior[models.RequiredWorkspaceProfileEnvKeys]; !exists {
		return candidate, nil
	}
	if err := json.Unmarshal([]byte(candidate), &next); err != nil {
		return "", err
	}
	if next == nil {
		next = make(map[string]interface{})
	}
	raw, ok := prior[models.RequiredWorkspaceProfileEnvKeys].(string)
	if !ok {
		return "", errors.New("invalid required workspace input provenance")
	}
	var names []string
	if err := json.Unmarshal([]byte(raw), &names); err != nil {
		return "", err
	}
	next, err = unionWorkspaceSlotKeys(next, names)
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(next)
	return string(encoded), err
}
