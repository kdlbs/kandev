package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

// awaitWorkflowInitialAgentTx marks a task whose first workflow session was
// just created, so the first agent that runs can be recorded.
func (r *Repository) awaitWorkflowInitialAgentTx(ctx context.Context, tx *sqlx.Tx, taskID string) error {
	_, err := r.setTaskMetadataKeyIfAbsentWithoutTimestampWithExecutor(
		ctx, tx, taskID, models.MetaKeyWorkflowInitialAgent, struct{}{},
	)
	return err
}

// commitSessionStateWrite commits a guarded runtime state write. A session
// entering RUNNING settles the task's initial agent in the same transaction.
// Writes without a transaction have already taken effect.
func (r *Repository) commitSessionStateWrite(
	ctx context.Context, tx *sqlx.Tx, sessionID string, state models.TaskSessionState, changed bool,
) error {
	if tx == nil {
		return nil
	}
	if changed && state == models.TaskSessionStateRunning {
		if err := r.recordWorkflowInitialAgentTx(ctx, tx, sessionID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// recordWorkflowInitialAgentTx records the session's agent family and the
// task's current step when no workflow agent has run on the task before. The
// caller must hold the task row lock. An unresolvable family is recorded as
// empty so a later agent cannot take its place.
func (r *Repository) recordWorkflowInitialAgentTx(ctx context.Context, tx *sqlx.Tx, sessionID string) error {
	var taskID, stepID, taskMetadata, sessionMetadata, profileSnapshot string
	var routeGeneration int64
	err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT t.id, COALESCE(t.workflow_step_id, ''), COALESCE(t.metadata, ''),
		       COALESCE(ts.metadata, ''), COALESCE(ts.agent_profile_snapshot, ''),
		       COALESCE(ts.route_generation, 0)
		FROM task_sessions ts JOIN tasks t ON t.id = ts.task_id
		WHERE ts.id = ?
	`), sessionID).Scan(&taskID, &stepID, &taskMetadata, &sessionMetadata, &profileSnapshot, &routeGeneration)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read initial workflow agent: %w", err)
	}
	if !models.WorkflowInitialAgentPending(decodeTaskMetadata(sql.NullString{String: taskMetadata, Valid: true})) {
		return nil
	}
	session := models.TaskSession{}
	if err := unmarshalSessionJSON(sessionMetadata, &session.Metadata, "agent session metadata"); err != nil {
		return err
	}
	if session.IsAdHoc() {
		return nil
	}
	// A malformed snapshot cannot identify a family; record it as empty so a
	// later agent cannot claim the first run.
	if err := unmarshalSessionJSON(profileSnapshot, &session.AgentProfileSnapshot, "agent profile snapshot"); err != nil {
		session.AgentProfileSnapshot = nil
	}
	family, _ := session.AgentProfileSnapshot["agent_name"].(string)
	// A routed session's snapshot describes the candidate that Dynamic picked.
	if routeGeneration > 0 {
		family = models.DynamicAgentFamily
	}
	return r.setWorkflowInitialAgentTx(ctx, tx, taskID, models.WorkflowInitialAgent{AgentName: family, WorkflowStepID: stepID})
}

func (r *Repository) setWorkflowInitialAgentTx(
	ctx context.Context, tx *sqlx.Tx, taskID string, initial models.WorkflowInitialAgent,
) error {
	payload, err := json.Marshal(initial)
	if err != nil {
		return err
	}
	query := `UPDATE tasks SET metadata = json_set(metadata, ?, json(?)) WHERE id = ?`
	path := jsonPath(models.MetaKeyWorkflowInitialAgent)
	if dialect.IsPostgres(r.db.DriverName()) {
		query = `UPDATE tasks SET metadata = jsonb_set(metadata::jsonb, ARRAY[?]::text[], ?::jsonb, true)::text WHERE id = ?`
		path = models.MetaKeyWorkflowInitialAgent
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(query), path, string(payload), taskID)
	return err
}

// lockSessionTaskTx takes the task row lock before a session row is written,
// matching the lock order of the other runtime state writers. SQLite already
// serializes writers.
func (r *Repository) lockSessionTaskTx(ctx context.Context, tx *sqlx.Tx, sessionID string) error {
	if !dialect.IsPostgres(r.db.DriverName()) {
		return nil
	}
	var taskID string
	err := tx.QueryRowContext(ctx, r.db.Rebind(
		`SELECT id FROM tasks WHERE id = (SELECT task_id FROM task_sessions WHERE id = ?) FOR UPDATE`,
	), sessionID).Scan(&taskID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

// preserveWorkflowInitialAgent keeps the stored initial agent when a full task
// row is written from an older copy.
func preserveWorkflowInitialAgent(task *models.Task, stored map[string]interface{}) {
	value, ok := stored[models.MetaKeyWorkflowInitialAgent]
	if !ok {
		delete(task.Metadata, models.MetaKeyWorkflowInitialAgent)
		return
	}
	if task.Metadata == nil {
		task.Metadata = make(map[string]interface{})
	}
	task.Metadata[models.MetaKeyWorkflowInitialAgent] = value
}
