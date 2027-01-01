package sqlite

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/models"
)

// ListActiveSessionMonitoring returns only fields used to classify stalled sessions.
func (r *Repository) ListActiveSessionMonitoring(ctx context.Context, taskID string) ([]*models.ActiveSessionMonitoring, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT id, task_id, state, updated_at, metadata FROM task_sessions
		WHERE task_id = ? AND state IN ('CREATED', 'STARTING', 'RUNNING', 'WAITING_FOR_INPUT')
		ORDER BY started_at DESC`), taskID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var sessions []*models.ActiveSessionMonitoring
	for rows.Next() {
		session := &models.ActiveSessionMonitoring{}
		var state, metadata string
		if err := rows.Scan(&session.ID, &session.TaskID, &state, &session.UpdatedAt, &metadata); err != nil {
			return nil, err
		}
		session.State = models.TaskSessionState(state)
		if err := unmarshalSessionJSON(metadata, &session.Metadata, "agent session metadata"); err != nil {
			return nil, err
		}
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

// ActiveTurnSessionIDs returns sessions with an authoritative open turn.
func (r *Repository) ActiveTurnSessionIDs(ctx context.Context, sessionIDs []string) (map[string]bool, error) {
	active := make(map[string]bool, len(sessionIDs))
	for start := 0; start < len(sessionIDs); start += sqliteMaxHostParams {
		end := min(start+sqliteMaxHostParams, len(sessionIDs))
		if err := r.appendActiveTurnSessionIDs(ctx, sessionIDs[start:end], active); err != nil {
			return nil, err
		}
	}
	return active, nil
}

func (r *Repository) appendActiveTurnSessionIDs(ctx context.Context, ids []string, active map[string]bool) error {
	predicate, ordering := currentTurnAuthority(r.ro.DriverName(), "turn_row")
	query := fmt.Sprintf(`
		SELECT id, task_session_id, task_id, execution_profile_id, route_generation, usage_binding_id,
		       started_at, completed_at, metadata, created_at, updated_at
		FROM (
			SELECT turn_row.*, ROW_NUMBER() OVER (PARTITION BY turn_row.task_session_id ORDER BY %s) AS row_number
			FROM task_session_turns turn_row
			WHERE turn_row.task_session_id IN (?) AND turn_row.completed_at IS NULL AND %s
		) ranked WHERE row_number = 1`, ordering, predicate)
	query, args, err := sqlx.In(query, ids)
	if err != nil {
		return err
	}
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		turn, err := scanTurn(rows)
		if err != nil {
			return err
		}
		active[turn.TaskSessionID] = true
	}
	return rows.Err()
}
