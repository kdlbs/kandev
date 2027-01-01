package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

type workflowSnapshotQueryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// errSnapshotWorkflowNotFound reports a task that names a workflow without a row.
var errSnapshotWorkflowNotFound = errors.New("workflow not found while capturing profile snapshot")

// buildWorkflowProfileSnapshotTx reads the workflow's current profiles inside
// the caller's transaction. The default and the steps come from one statement
// so a settings edit committed meanwhile cannot mix two versions of them.
func (r *Repository) buildWorkflowProfileSnapshotTx(
	ctx context.Context, queryer workflowSnapshotQueryer, workflowID string,
) (*models.WorkflowProfileSnapshot, error) {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return nil, fmt.Errorf("workflow id is required for profile snapshot")
	}
	rows, err := queryer.QueryContext(ctx, r.db.Rebind(`
		SELECT COALESCE(w.agent_profile_id, ''), COALESCE(s.id, ''),
			COALESCE(s.agent_profile_id, ''), s.session_target, COALESCE(s.events, '')
		FROM workflows w
		LEFT JOIN workflow_steps s ON s.workflow_id = w.id
		WHERE w.id = ?
		ORDER BY s.position, s.id
	`), workflowID)
	if err != nil {
		return nil, fmt.Errorf("read workflow %q profiles: %w", workflowID, err)
	}
	defer func() { _ = rows.Close() }()
	var snapshot *models.WorkflowProfileSnapshot
	for rows.Next() {
		var defaultProfileID, stepID, profileID, events string
		var sessionTarget sql.NullString
		if err := rows.Scan(&defaultProfileID, &stepID, &profileID, &sessionTarget, &events); err != nil {
			return nil, fmt.Errorf("scan workflow %q profiles: %w", workflowID, err)
		}
		if snapshot == nil {
			snapshot = &models.WorkflowProfileSnapshot{WorkflowID: workflowID, DefaultProfileID: defaultProfileID}
		}
		if stepID == "" || jsonColumnPresent(sessionTarget) {
			continue
		}
		rules, err := snapshotAgentRules(events)
		if err != nil {
			return nil, fmt.Errorf("read step %q agent rules: %w", stepID, err)
		}
		snapshot.Steps = append(snapshot.Steps, models.WorkflowProfileSnapshotStep{
			StepID: stepID, ProfileID: profileID, AgentRules: rules,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate workflow %q profiles: %w", workflowID, err)
	}
	if snapshot == nil {
		return nil, fmt.Errorf("%w: %s", errSnapshotWorkflowNotFound, workflowID)
	}
	if err := snapshot.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", models.ErrInvalidWorkflowProfileSnapshot, err)
	}
	return snapshot, nil
}

func snapshotAgentRules(rawEvents string) ([]models.WorkflowProfileSnapshotRule, error) {
	if rawEvents == "" {
		return nil, nil
	}
	var events wfmodels.StepEvents
	if err := json.Unmarshal([]byte(rawEvents), &events); err != nil {
		return nil, err
	}
	rules, err := events.AgentRules()
	if err != nil {
		return nil, err
	}
	var recorded []models.WorkflowProfileSnapshotRule
	for _, rule := range rules {
		recorded = append(recorded, models.WorkflowProfileSnapshotRule{
			InitialAgentName: rule.InitialAgentName, ProfileID: rule.AgentProfileID,
		})
	}
	return recorded, nil
}

// jsonColumnPresent reports whether a nullable JSON column holds a value.
func jsonColumnPresent(column sql.NullString) bool {
	text := strings.TrimSpace(column.String)
	return column.Valid && text != "" && text != "null"
}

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

// capturable reports whether an agent start may pin this task.
func (state *workflowSnapshotCaptureState) capturable() bool {
	return state.workflowID != "" && !state.office && !state.task.IsEphemeral &&
		state.pinning == models.WorkflowProfilePinningEligible
}

// CaptureWorkflowProfileSnapshot writes the task's pinned routing record at
// its first admitted agent start. It is write-once: a competing caller sees
// the committed record and returns it unchanged. captured reports whether this
// call wrote the record. An ad hoc start, Office task, missing workflow, or
// task not marked eligible exits without writing.
func (r *Repository) CaptureWorkflowProfileSnapshot(
	ctx context.Context, taskID string, adHoc bool,
) (snapshot *models.WorkflowProfileSnapshot, captured bool, err error) {
	if adHoc || strings.TrimSpace(taskID) == "" {
		return nil, false, nil
	}
	tx, err := r.db.BeginTx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	state, err := r.loadWorkflowSnapshotCaptureStateTx(ctx, tx, taskID)
	if err != nil {
		return nil, false, err
	}
	stored, err := models.DecodeWorkflowProfileSnapshot(state.storedSnapshot)
	if err != nil || stored != nil || !state.capturable() {
		return stored, false, err
	}
	snapshot, err = r.buildWorkflowProfileSnapshotTx(ctx, tx, state.workflowID)
	if errors.Is(err, errSnapshotWorkflowNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	captured, err = r.insertWorkflowProfileSnapshotTx(ctx, tx, taskID, snapshot)
	if err != nil || !captured {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return snapshot, true, nil
}

func (r *Repository) insertWorkflowProfileSnapshotTx(
	ctx context.Context, tx *sql.Tx, taskID string, snapshot *models.WorkflowProfileSnapshot,
) (bool, error) {
	encoded, err := models.EncodeWorkflowProfileSnapshot(snapshot)
	if err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE tasks SET workflow_profile_snapshot = ?
		WHERE id = ? AND workflow_profile_snapshot IS NULL
		  AND COALESCE(workflow_profile_pinning, '') = ?
	`), encoded, taskID, models.WorkflowProfilePinningEligible)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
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
	var raw sql.NullString
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT workflow_profile_snapshot FROM tasks WHERE id = ?
	`), taskID).Scan(&raw); err != nil {
		return fmt.Errorf("read pinned profile snapshot during workflow change: %w", err)
	}
	if !jsonColumnPresent(raw) {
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
	// workflow_initial_session is nested, so metadataText cannot read it.
	var initialSession string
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
