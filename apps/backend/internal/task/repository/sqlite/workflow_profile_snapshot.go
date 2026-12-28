package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

type workflowSnapshotQueryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// buildWorkflowProfileSnapshotTx reads the workflow's current profiles inside
// the caller's transaction so capture commits the exact settings it observed.
func (r *Repository) buildWorkflowProfileSnapshotTx(
	ctx context.Context, queryer workflowSnapshotQueryer, workflowID string,
) (*models.WorkflowProfileSnapshot, error) {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("workflow id is required for profile snapshot")
	}
	var defaultProfileID string
	err := queryer.QueryRowContext(ctx, r.db.Rebind(`
		SELECT COALESCE(agent_profile_id, '') FROM workflows WHERE id = ?
	`), workflowID).Scan(&defaultProfileID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("workflow %q not found while capturing profile snapshot", workflowID)
	}
	if err != nil {
		return nil, fmt.Errorf("read workflow %q default profile: %w", workflowID, err)
	}
	rows, err := queryer.QueryContext(ctx, r.db.Rebind(`
		SELECT id, COALESCE(agent_profile_id, ''), session_target
		FROM workflow_steps
		WHERE workflow_id = ?
		ORDER BY position, id
	`), workflowID)
	if err != nil {
		return nil, fmt.Errorf("read workflow %q steps: %w", workflowID, err)
	}
	defer func() { _ = rows.Close() }()
	snapshot := &models.WorkflowProfileSnapshot{
		WorkflowID:       workflowID,
		DefaultProfileID: strings.TrimSpace(defaultProfileID),
	}
	for rows.Next() {
		var stepID, profileID string
		var sessionTarget sql.NullString
		if err := rows.Scan(&stepID, &profileID, &sessionTarget); err != nil {
			return nil, fmt.Errorf("scan workflow %q step profile: %w", workflowID, err)
		}
		if sessionTarget.Valid {
			trimmed := strings.TrimSpace(sessionTarget.String)
			if trimmed != "" && trimmed != "null" {
				continue
			}
		}
		snapshot.Steps = append(snapshot.Steps, models.WorkflowProfileSnapshotStep{
			StepID:    strings.TrimSpace(stepID),
			ProfileID: strings.TrimSpace(profileID),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate workflow %q step profiles: %w", workflowID, err)
	}
	if err := snapshot.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", models.ErrInvalidWorkflowProfileSnapshot, err)
	}
	return snapshot, nil
}

// CaptureWorkflowProfileSnapshot writes the task's pinned routing record at
// its first admitted agent start. It is write-once: a competing caller sees
// the committed record and returns it unchanged. An ad hoc start, Office task,
// missing workflow, already pinned task, or task not marked eligible exits
// without writing.
type workflowSnapshotCaptureState struct {
	task           *models.Task
	workflowID     string
	pinning        string
	storedSnapshot string
	office         bool
}

func (r *Repository) loadWorkflowSnapshotCaptureStateTx(
	ctx context.Context, tx *sql.Tx, taskID string,
) (*workflowSnapshotCaptureState, error) {
	if err := r.lockTaskHierarchy(ctx, tx, nil, []string{taskID}); err != nil {
		return nil, err
	}
	task, err := r.scanSingleTask(tx.QueryRowContext(ctx, r.db.Rebind(
		`SELECT `+taskSelectColumns("t")+` FROM tasks t WHERE t.id = ?`), taskID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: %s", ErrTaskNotFound, taskID)
	}
	if err != nil {
		return nil, err
	}
	if err := r.lockTaskUpdateSteps(ctx, tx, task); err != nil {
		return nil, err
	}
	workflowID, _, found, err := r.readTaskStepInTx(ctx, tx, taskID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("%w: %s", ErrTaskNotFound, taskID)
	}
	state := &workflowSnapshotCaptureState{task: task, workflowID: workflowID}
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT COALESCE(workflow_profile_pinning, ''), COALESCE(workflow_profile_snapshot, ''),
			COALESCE(workflow_id, ''), `+isFromOfficeProjection("tasks")+`
		FROM tasks WHERE id = ?
	`), taskID).Scan(&state.pinning, &state.storedSnapshot, &state.workflowID, &state.office); err != nil {
		return nil, err
	}
	return state, nil
}

func (r *Repository) CaptureWorkflowProfileSnapshot(
	ctx context.Context, taskID string, adHoc bool,
) (*models.WorkflowProfileSnapshot, error) {
	if adHoc || strings.TrimSpace(taskID) == "" {
		return nil, nil
	}
	tx, err := r.db.BeginTx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	state, err := r.loadWorkflowSnapshotCaptureStateTx(ctx, tx, taskID)
	if err != nil {
		return nil, err
	}
	stored := strings.TrimSpace(state.storedSnapshot)
	if stored != "" && stored != "null" {
		snapshot, decodeErr := models.DecodeWorkflowProfileSnapshot(stored)
		if decodeErr != nil {
			return nil, decodeErr
		}
		return snapshot, tx.Commit()
	}
	if state.workflowID == "" || state.office || state.task.IsEphemeral ||
		state.pinning != models.WorkflowProfilePinningEligible {
		return nil, tx.Commit()
	}
	snapshot, err := r.buildWorkflowProfileSnapshotTx(ctx, tx, state.workflowID)
	if err != nil {
		return nil, err
	}
	encoded, err := models.EncodeWorkflowProfileSnapshot(snapshot)
	if err != nil {
		return nil, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET workflow_profile_snapshot = ?
		WHERE id = ? AND workflow_profile_snapshot IS NULL
		  AND COALESCE(workflow_profile_pinning, '') = ?
	`), encoded, taskID, models.WorkflowProfilePinningEligible)
	if err != nil {
		return nil, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if rows == 0 {
		return nil, tx.Commit()
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return snapshot, nil
}

// recaptureWorkflowProfileSnapshotTx replaces a pinned task's record when its
// workflow changes. Unpinned tasks stay unpinned; every workflow-changing
// transition flows through recordStepTransition, so this is the single
// recapture boundary.
func (r *Repository) recaptureWorkflowProfileSnapshotTx(
	ctx context.Context, tx stepTransitionTx, taskID, fromWorkflowID, toWorkflowID string,
) error {
	if strings.TrimSpace(fromWorkflowID) == "" || strings.TrimSpace(toWorkflowID) == "" ||
		fromWorkflowID == toWorkflowID {
		return nil
	}
	var pinned bool
	var raw sql.NullString
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT workflow_profile_snapshot FROM tasks WHERE id = ?
	`), taskID).Scan(&raw); err != nil {
		return fmt.Errorf("read pinned profile snapshot during workflow change: %w", err)
	}
	pinned = raw.Valid && strings.TrimSpace(raw.String) != "" && strings.TrimSpace(raw.String) != "null"
	if !pinned {
		return nil
	}
	snapshot, err := r.buildWorkflowProfileSnapshotTx(ctx, tx, toWorkflowID)
	if err != nil {
		return err
	}
	encoded, err := models.EncodeWorkflowProfileSnapshot(snapshot)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET workflow_profile_snapshot = ?
		WHERE id = ? AND workflow_profile_snapshot IS NOT NULL
	`), encoded, taskID); err != nil {
		return fmt.Errorf("recapture pinned profile snapshot: %w", err)
	}
	return nil
}

// classifyWorkflowProfilePinning assigns durable eligibility to legacy tasks
// in one replayable statement. Only NULL rows are classified, so an
// interrupted upgrade safely retries and already classified rows never move.
func (r *Repository) classifyWorkflowProfilePinning(ctx context.Context) error {
	driver := r.db.DriverName()
	postgres := dialect.IsPostgres(driver)
	metadataText := func(column, key string) string {
		if postgres {
			object := "CASE WHEN " + column + " IS NULL OR " + column + " = 'null' OR " + column + " = '' THEN '{}'::jsonb ELSE " + column + "::jsonb END"
			return "COALESCE(jsonb_extract_path_text(" + object + ", '" + key + "'), '')"
		}
		object := "CASE WHEN " + column + " IS NULL OR " + column + " = 'null' OR " + column + " = '' THEN '{}' ELSE " + column + " END"
		return "COALESCE(json_extract(" + object + ", '$." + key + "'), '')"
	}
	adHocSession := func() string {
		if postgres {
			return metadataText("s.metadata", "ad_hoc") + " IN ('true', '1')"
		}
		return metadataText("s.metadata", "ad_hoc") + " IN ('true', '1', 1)"
	}
	startAttempt := metadataText("s.metadata", "agent_start_attempt_id")
	initialSession := metadataText("tasks.metadata", "workflow_initial_session.session_id")
	// Session metadata is a JSON object; workflow_initial_session is nested.
	if postgres {
		initialSession = "COALESCE(jsonb_extract_path_text(" +
			"CASE WHEN tasks.metadata IS NULL OR tasks.metadata = 'null' OR tasks.metadata = '' THEN '{}'::jsonb ELSE tasks.metadata::jsonb END, " +
			"'workflow_initial_session', 'session_id'), '')"
	} else {
		initialSession = "COALESCE(json_extract(" +
			"CASE WHEN tasks.metadata IS NULL OR tasks.metadata = 'null' OR tasks.metadata = '' THEN '{}' ELSE tasks.metadata END, " +
			"'$.workflow_initial_session.session_id'), '')"
	}
	eligible := fmt.Sprintf(`(
		COALESCE(tasks.state, '') IN ('TODO', 'CREATED')
		AND NOT EXISTS (
			SELECT 1 FROM task_sessions s
			WHERE s.task_id = tasks.id
			  AND NOT (%s)
			  AND (s.state <> 'CREATED' OR COALESCE(%s, '') <> '')
		)
		AND (
			%s = ''
			OR EXISTS (
				SELECT 1 FROM task_sessions s2
				WHERE s2.task_id = tasks.id AND s2.id = %s
			)
		)
		AND NOT EXISTS (SELECT 1 FROM task_usage_events u WHERE u.task_id = tasks.id)
		AND NOT EXISTS (
			SELECT 1 FROM task_workflow_session_bindings b
			WHERE b.task_id = tasks.id
			  AND (b.session_id IS NULL OR b.session_id = '' OR NOT EXISTS (
				SELECT 1 FROM task_sessions s3 WHERE s3.id = b.session_id AND s3.task_id = tasks.id
			  ))
		)
	)`, adHocSession(), startAttempt, initialSession, initialSession)
	query := fmt.Sprintf(`
		UPDATE tasks
		SET workflow_profile_pinning = CASE WHEN %s THEN ? ELSE ? END
		WHERE workflow_profile_pinning IS NULL
	`, eligible)
	if _, err := r.db.ExecContext(ctx, r.db.Rebind(query),
		models.WorkflowProfilePinningEligible, models.WorkflowProfilePinningLive); err != nil {
		return fmt.Errorf("classify task workflow profile pinning: %w", err)
	}
	return nil
}
