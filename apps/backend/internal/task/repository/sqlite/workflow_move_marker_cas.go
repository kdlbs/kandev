package sqlite

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/db/dialect"
)

// RemoveTaskMetadataKeyIfField removes one metadata object only when its
// nested string field still equals expected. The comparison and removal are
// one statement, so a caller holding an older copy cannot remove a newer one.
func (r *Repository) RemoveTaskMetadataKeyIfField(
	ctx context.Context,
	taskID, key, field, expected string,
) (bool, error) {
	if strings.TrimSpace(expected) == "" || strings.TrimSpace(field) == "" {
		return false, nil
	}
	var query string
	var args []interface{}
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `
			UPDATE tasks
			SET metadata = (CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END #- ARRAY[?]::text[])::text, updated_at = ?
			WHERE id = ? AND jsonb_extract_path_text(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ?, ?) = ?
		`
		args = []interface{}{key, time.Now().UTC(), taskID, key, field, expected}
	} else {
		path := jsonPath(key)
		query = `
			UPDATE tasks
			SET metadata = json_remove(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?), updated_at = ?
			WHERE id = ? AND json_extract(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) = ?
		`
		args = []interface{}{path, time.Now().UTC(), taskID, path + "." + field, expected}
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// SetTaskMetadataKeyIfAbsentAtStep writes one task metadata key only while
// the key is absent and the task is still in stepID. Restoring a consumed
// one-shot value uses it so the value never replaces a newer one or outlives
// the step entry it belonged to.
func (r *Repository) SetTaskMetadataKeyIfAbsentAtStep(
	ctx context.Context,
	taskID, stepID, key string,
	value interface{},
) (bool, error) {
	if strings.TrimSpace(stepID) == "" {
		return false, nil
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	var query string
	path := key
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `UPDATE tasks
			SET metadata = jsonb_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ARRAY[?]::text[], ?::jsonb, true)::text, updated_at = ?
			WHERE id = ? AND workflow_step_id = ? AND jsonb_extract_path(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}'::jsonb ELSE metadata::jsonb END, ?) IS NULL`
	} else {
		path = jsonPath(key)
		query = `UPDATE tasks
			SET metadata = json_set(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?, json(?)), updated_at = ?
			WHERE id = ? AND workflow_step_id = ? AND json_type(CASE WHEN metadata IS NULL OR metadata = 'null' OR metadata = '' THEN '{}' ELSE metadata END, ?) IS NULL`
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), path, string(payload), time.Now().UTC(), taskID, stepID, path)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}
