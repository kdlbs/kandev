package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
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

// TakeTaskDeferredEntry claims a task's deferred start for the step entry the
// caller observed. It matches only while the task is still in stepID and its
// workflow move marker still names moveID, or is absent when moveID is empty.
// On a match it removes the deferred_launch launch-intent keys and the marker
// in one transaction, so no launcher holds one without the other. A mismatch,
// or a task with no launch keys left to take, changes nothing and returns ok
// false.
func (r *Repository) TakeTaskDeferredEntry(
	ctx context.Context, taskID, stepID, moveID string,
) (claim *models.DeferredEntryClaim, ok bool, err error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()

	_, currentStep, found, err := r.readTaskStepInTx(ctx, tx, taskID)
	if err != nil || !found || currentStep != stepID {
		return nil, false, err
	}
	metadata, err := r.lockMetadataRow(ctx, tx, "tasks", "task", taskID)
	if err != nil {
		return nil, false, err
	}
	marker, err := workflowMoveMarker(metadata)
	if err != nil {
		return nil, false, err
	}
	if markerMoveID(marker) != moveID {
		return nil, false, nil
	}
	transitionID, err := r.getLatestTaskStepTransitionIDTx(ctx, tx, taskID)
	if err != nil {
		return nil, false, err
	}
	launchKeys, err := r.takeDeferredLaunchKeysLocked(ctx, tx, taskID, metadata)
	if err != nil || len(launchKeys) == 0 {
		return nil, false, err
	}
	if marker != nil {
		if _, err := r.removeTaskMetadataKeyWithExecutor(ctx, tx, taskID, models.MetaKeyWorkflowMovePending); err != nil {
			return nil, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return &models.DeferredEntryClaim{LaunchKeys: launchKeys, Marker: marker, TransitionID: transitionID}, true, nil
}

// RestoreTaskDeferredEntry returns a claim after a failed launch, in one
// transaction. The launch keys always merge back, because the start request
// belongs to the task. The marker returns only while no step transition has
// followed the claim and no newer marker exists, so it never revives the
// options of an earlier visit to the same step.
func (r *Repository) RestoreTaskDeferredEntry(ctx context.Context, taskID string, claim *models.DeferredEntryClaim) error {
	if claim == nil || (len(claim.LaunchKeys) == 0 && claim.Marker == nil) {
		return nil
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	metadata, err := r.lockMetadataRow(ctx, tx, "tasks", "task", taskID)
	if err != nil {
		return err
	}
	if len(claim.LaunchKeys) > 0 {
		record, _, err := decodeDeferredLaunch(metadata)
		if err != nil {
			return err
		}
		merged := make(map[string]interface{}, len(record)+len(claim.LaunchKeys))
		maps.Copy(merged, record)
		maps.Copy(merged, claim.LaunchKeys)
		if err := r.writeDeferredLaunchLocked(ctx, tx, taskID, merged); err != nil {
			return err
		}
	}
	if claim.Marker != nil {
		if err := r.restoreMarkerLocked(ctx, tx, taskID, metadata, claim); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repository) restoreMarkerLocked(
	ctx context.Context, tx *sqlx.Tx, taskID, metadata string, claim *models.DeferredEntryClaim,
) error {
	current, err := workflowMoveMarker(metadata)
	if err != nil || current != nil {
		return err
	}
	transitionID, err := r.getLatestTaskStepTransitionIDTx(ctx, tx, taskID)
	if err != nil || transitionID != claim.TransitionID {
		return err
	}
	return r.setTaskMetadataKeyWithExecutor(ctx, tx, taskID, models.MetaKeyWorkflowMovePending, claim.Marker, r.nowUTC())
}

// takeDeferredLaunchKeysLocked removes the launch-intent keys from the
// deferred_launch record the transaction already holds, leaving ceiling keys.
func (r *Repository) takeDeferredLaunchKeysLocked(
	ctx context.Context, tx *sqlx.Tx, taskID, metadata string,
) (map[string]interface{}, error) {
	record, prior, err := decodeDeferredLaunch(metadata)
	if err != nil || !prior.present {
		return nil, err
	}
	if record == nil {
		return nil, fmt.Errorf("%s on task %s is not a JSON object", models.MetaKeyDeferredLaunch, taskID)
	}
	claimed := make(map[string]interface{})
	retained := make(map[string]interface{})
	for key, value := range record {
		if models.IsCeilingRecordKey(key) {
			retained[key] = value
			continue
		}
		claimed[key] = value
	}
	if len(claimed) == 0 {
		return nil, nil
	}
	if len(retained) == 0 {
		_, err = r.removeTaskMetadataKeyWithExecutor(ctx, tx, taskID, models.MetaKeyDeferredLaunch)
		return claimed, err
	}
	return claimed, r.writeDeferredLaunchLocked(ctx, tx, taskID, retained)
}

// workflowMoveMarker decodes the task's workflow move marker, or nil.
func workflowMoveMarker(metadataJSON string) (interface{}, error) {
	if strings.TrimSpace(metadataJSON) == "" || strings.TrimSpace(metadataJSON) == jsonNull {
		return nil, nil
	}
	var metadata map[string]interface{}
	if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
		return nil, fmt.Errorf("failed to parse metadata: %w", err)
	}
	return metadata[models.MetaKeyWorkflowMovePending], nil
}

func markerMoveID(marker interface{}) string {
	fields, _ := marker.(map[string]interface{})
	moveID, _ := fields[models.WorkflowMoveMarkerIDField].(string)
	return moveID
}
