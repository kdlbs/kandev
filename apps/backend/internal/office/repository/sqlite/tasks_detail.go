package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

// TaskExecutionFields holds the execution-related fields from a task row.
// The legacy execution_policy / execution_state columns were dropped in
// Phase 4 of task-model-unification; stage progression is now owned by
// the workflow engine.
type TaskExecutionFields struct {
	ID                     string `db:"id"`
	AssigneeAgentProfileID string `db:"assignee_agent_profile_id"`
	State                  string `db:"state"`
	WorkspaceID            string `db:"workspace_id"`
	IsFromOffice           bool   `db:"is_from_office"`
	AssignmentGeneration   int64  `db:"assignment_generation"`
	Archived               bool   `db:"archived"`
}

// GetTaskExecutionFields returns the execution-related fields for a task.
func (r *Repository) GetTaskExecutionFields(ctx context.Context, taskID string) (*TaskExecutionFields, error) {
	var fields TaskExecutionFields
	err := r.ro.QueryRowxContext(ctx, r.ro.Rebind(`
		SELECT tasks.id,
		       `+RunnerProjection("tasks")+` as assignee_agent_profile_id,
		       COALESCE(tasks.state, '') as state,
		       COALESCE(tasks.workspace_id, '') as workspace_id,
		       `+taskrepo.IsFromOfficePredicate("tasks")+` AS is_from_office,
		       COALESCE(tasks.assignment_generation, 0) as assignment_generation,
		       (tasks.archived_at IS NOT NULL) as archived
		FROM tasks WHERE tasks.id = ?
	`), taskID).StructScan(&fields)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: %s", ErrTaskNotFound, taskID)
	}
	if err != nil {
		return nil, err
	}
	return &fields, nil
}

// GetTaskSessionBinding returns the task and Office agent identity recorded on
// a session. Submission admission uses it to reject a stale ?session_id.
func (r *Repository) GetTaskSessionBinding(
	ctx context.Context, sessionID string,
) (taskID, agentProfileID string, err error) {
	err = r.ro.QueryRowxContext(ctx, r.ro.Rebind(`
		SELECT COALESCE(task_id, ''), COALESCE(agent_profile_id, '')
		FROM task_sessions WHERE id = ?
	`), sessionID).Scan(&taskID, &agentProfileID)
	return taskID, agentProfileID, err
}

// GetTaskMetadata returns the raw metadata map for a task, read directly
// off the tasks.metadata JSON column for the task-boundary causation
// carrier (AC-OFFICE-RUN-CAUSATION-001.18). Returns a nil map, not an
// error, when metadata is empty, absent, or fails to parse — the caller
// treats a nil map as "no carrier to read" rather than a lookup failure.
func (r *Repository) GetTaskMetadata(ctx context.Context, taskID string) (map[string]interface{}, error) {
	var raw sql.NullString
	err := r.ro.QueryRowxContext(ctx, r.ro.Rebind(`
		SELECT metadata FROM tasks WHERE id = ?
	`), taskID).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: %s", ErrTaskNotFound, taskID)
	}
	if err != nil {
		return nil, err
	}
	if !raw.Valid || raw.String == "" {
		return nil, nil
	}
	var metadata map[string]interface{}
	if err := json.Unmarshal([]byte(raw.String), &metadata); err != nil {
		return nil, nil
	}
	return metadata, nil
}

// GetTaskProjectID returns the project_id for a task, or an empty string if unset.
func (r *Repository) GetTaskProjectID(ctx context.Context, taskID string) (string, error) {
	var projectID string
	err := r.ro.QueryRowxContext(ctx, r.ro.Rebind(`
		SELECT COALESCE(project_id, '') FROM tasks WHERE id = ?
	`), taskID).Scan(&projectID)
	if err == sql.ErrNoRows {
		return "", fmt.Errorf("task not found: %s", taskID)
	}
	return projectID, err
}

// UpdateTaskAssignee writes (or clears) the per-task runner participant
// row for a task. ADR 0005 Wave F replaced the legacy
// tasks.assignee_agent_profile_id column with a 'runner' row in
// workflow_step_participants; the row is keyed by (step_id, task_id).
//
// An empty assigneeID clears the runner participant. The updated_at on
// the task is bumped so dashboards still observe a "task changed"
// timestamp.
//
// Tasks created outside a workflow (e.g. channel tasks) have no
// workflow_step_id; for those we key the runner row on (step_id="",
// task_id) so the projection's per-task runner clause still resolves it
// (the (step_id="" / step_id="") match holds because the SELECT joins
// step_id = task.workflow_step_id which is also "").
//
// This is one of the two assignment_generation bump sites (the other is
// insertTaskTx -> upsertRunnerInTx on create). It increments
// tasks.assignment_generation unconditionally on every committed call —
// including a repeat assignment to the agent that already holds the seat,
// which is a real occurrence, not a no-op — and reads the new value back
// inside this same transaction before Commit, returning it so callers carry
// it forward instead of re-reading it later (a later re-read could observe a
// different, more recent occurrence's value). A read-back failure rolls the
// whole assignment back rather than commit a write whose generation could
// not be reported.
func (r *Repository) UpdateTaskAssignee(ctx context.Context, taskID, assigneeID string) (int64, error) {
	var stepID string
	err := r.ro.QueryRowxContext(ctx, r.ro.Rebind(
		`SELECT COALESCE(workflow_step_id, '') FROM tasks WHERE id = ?`),
		taskID).Scan(&stepID)
	if err != nil {
		if err == sql.ErrNoRows {
			return 0, fmt.Errorf("task not found: %s", taskID)
		}
		return 0, err
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	if assigneeID == "" {
		if _, err := tx.ExecContext(ctx, tx.Rebind(`
			DELETE FROM workflow_step_participants
			WHERE step_id = ? AND task_id = ? AND role = 'runner'
		`), stepID, taskID); err != nil {
			return 0, err
		}
	} else {
		var existing string
		probeErr := tx.QueryRowxContext(ctx, tx.Rebind(`
			SELECT id FROM workflow_step_participants
			WHERE step_id = ? AND task_id = ? AND role = 'runner' LIMIT 1
		`), stepID, taskID).Scan(&existing)
		switch probeErr {
		case nil:
			if _, err := tx.ExecContext(ctx, tx.Rebind(
				`UPDATE workflow_step_participants SET agent_profile_id = ? WHERE id = ?`),
				assigneeID, existing); err != nil {
				return 0, err
			}
		case sql.ErrNoRows:
			if _, err := tx.ExecContext(ctx, tx.Rebind(`
				INSERT INTO workflow_step_participants
				(id, step_id, task_id, role, agent_profile_id, decision_required, position, created_at)
				VALUES (?, ?, ?, 'runner', ?, 0, 0, ?)
			`), newParticipantUUID(), stepID, taskID, assigneeID, time.Now().UTC()); err != nil {
				return 0, err
			}
		default:
			return 0, probeErr
		}
	}

	if _, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE tasks SET assignment_generation = assignment_generation + 1, updated_at = CURRENT_TIMESTAMP WHERE id = ?
	`), taskID); err != nil {
		return 0, err
	}

	var generation int64
	if err := tx.QueryRowxContext(ctx, tx.Rebind(
		`SELECT assignment_generation FROM tasks WHERE id = ?`),
		taskID).Scan(&generation); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return generation, nil
}

// TaskBasicInfo contains the minimal task fields needed for prompt building.
type TaskBasicInfo struct {
	Title       string `db:"title"`
	Description string `db:"description"`
	Identifier  string `db:"identifier"`
	Priority    string `db:"priority"`
	ProjectID   string `db:"project_id"`
}

// GetTaskBasicInfo returns minimal task data for prompt context.
// Returns nil, nil if the task is not found.
func (r *Repository) GetTaskBasicInfo(ctx context.Context, taskID string) (*TaskBasicInfo, error) {
	var info TaskBasicInfo
	err := r.ro.QueryRowxContext(ctx, r.ro.Rebind(`
		SELECT
			COALESCE(title, '') AS title,
			COALESCE(description, '') AS description,
			COALESCE(identifier, '') AS identifier,
			COALESCE(priority, 'medium') AS priority,
			COALESCE(project_id, '') AS project_id
		FROM tasks WHERE id = ?
	`), taskID).StructScan(&info)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &info, nil
}

// GetTaskIDByIdentifier returns the id of the task carrying the given
// human-readable identifier (e.g. "KAN-11") in a workspace. Identifiers are
// only unique per workspace. Returns "", nil when no task matches.
func (r *Repository) GetTaskIDByIdentifier(ctx context.Context, workspaceID, identifier string) (string, error) {
	var id string
	err := r.ro.QueryRowxContext(ctx, r.ro.Rebind(
		`SELECT id FROM tasks WHERE workspace_id = ? AND identifier = ? ORDER BY created_at, id LIMIT 1`,
	), workspaceID, identifier).Scan(&id)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get task by identifier %s: %w", identifier, err)
	}
	return id, nil
}
