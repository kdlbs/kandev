package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
)

// Interval kinds of task_deleted_session_intervals.
const (
	IntervalKindTurn  = "turn"
	IntervalKindChild = "child"
)

type deletedInterval struct {
	turnID, kind, sourceID, profileID string
	stepID                            sql.NullString
	transitionID                      sql.NullInt64
	startedAt                         sql.NullTime
	endedAt                           sql.NullTime
	endUnknown                        bool
}

// retainDeletedSessionIntervalsTx copies counted turns and child intervals
// before the session cascade removes them. It stores no message content.
func (r *Repository) retainDeletedSessionIntervalsTx(
	ctx context.Context, tx *sqlx.Tx, taskID, sessionID string,
) error {
	intervals, err := r.sessionTurnIntervalsTx(ctx, tx, sessionID)
	if err != nil {
		return err
	}
	children, err := r.sessionChildIntervalsTx(ctx, tx, sessionID)
	if err != nil {
		return err
	}
	for _, interval := range append(intervals, children...) {
		endUnknown := 0
		if interval.endUnknown {
			endUnknown = 1
		}
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`
			INSERT INTO task_deleted_session_intervals (
				task_id, session_id, turn_id, kind, source_id, agent_profile_id,
				workflow_step_id, workflow_transition_id, started_at, ended_at, end_unknown
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(task_id, session_id, kind, source_id) DO NOTHING
		`), taskID, sessionID, interval.turnID, interval.kind, interval.sourceID, interval.profileID,
			interval.stepID, interval.transitionID, interval.startedAt, interval.endedAt, endUnknown); err != nil {
			return fmt.Errorf("retain deleted session interval: %w", err)
		}
	}
	return nil
}

func (r *Repository) sessionTurnIntervalsTx(ctx context.Context, tx *sqlx.Tx, sessionID string) ([]deletedInterval, error) {
	rows, err := tx.QueryContext(ctx, r.db.Rebind(fmt.Sprintf(`
		SELECT turn_row.id, turn_row.execution_profile_id, turn_row.started_at, turn_row.completed_at,
			turn_row.metadata, COALESCE(s.agent_profile_id, '')
		FROM task_session_turns turn_row
		JOIN task_sessions s ON s.id = turn_row.task_session_id
		WHERE turn_row.task_session_id = ? AND %s
	AND NOT (%s)
	`, turnHistoryPredicate(r.db.DriverName(), "turn_row"),
		turnLifecycleOnlyPredicate(r.db.DriverName(), "turn_row"))), sessionID)
	if err != nil {
		return nil, fmt.Errorf("read deleted session turns: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []deletedInterval
	for rows.Next() {
		var item deletedInterval
		var executionProfile, sessionProfile string
		var metadata sql.NullString
		if err := rows.Scan(&item.turnID, &executionProfile, &item.startedAt, &item.endedAt, &metadata, &sessionProfile); err != nil {
			return nil, fmt.Errorf("scan deleted session turn: %w", err)
		}
		item.kind, item.sourceID, item.profileID = IntervalKindTurn, item.turnID, executionProfile
		if item.profileID == "" {
			item.profileID = sessionProfile
		}
		stamp := decodeTurnStepStamp(metadata.String)
		item.stepID, item.transitionID = stamp.stepID, stamp.transitionID
		item.endUnknown = turnEndUnknown(stamp.endUnknown, item.startedAt, item.endedAt)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *Repository) sessionChildIntervalsTx(ctx context.Context, tx *sqlx.Tx, sessionID string) ([]deletedInterval, error) {
	rows, err := tx.QueryContext(ctx, r.db.Rebind(`
		SELECT c.turn_id, c.agent_execution_id, c.tool_call_id, c.observed_at, c.settled_at,
			t.metadata, COALESCE(s.agent_profile_id, '')
		FROM task_session_subagents c
		JOIN task_sessions s ON s.id = c.task_session_id
		LEFT JOIN task_session_turns t ON t.id = c.turn_id
		WHERE c.task_session_id = ?
	`), sessionID)
	if err != nil {
		return nil, fmt.Errorf("read deleted session children: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []deletedInterval
	for rows.Next() {
		var item deletedInterval
		var turnID, metadata sql.NullString
		var executionID, toolCallID string
		if err := rows.Scan(&turnID, &executionID, &toolCallID, &item.startedAt, &item.endedAt, &metadata, &item.profileID); err != nil {
			return nil, fmt.Errorf("scan deleted session child: %w", err)
		}
		item.turnID, item.kind, item.sourceID = turnID.String, IntervalKindChild, executionID+"/"+toolCallID
		stamp := decodeTurnStepStamp(metadata.String)
		item.stepID, item.transitionID = stamp.stepID, stamp.transitionID
		out = append(out, item)
	}
	return out, rows.Err()
}

type turnStepStamp struct {
	stepID       sql.NullString
	transitionID sql.NullInt64
	endUnknown   bool
}

// decodeTurnStepStamp reads the step ownership recorded at turn start.
// Malformed metadata yields an empty stamp.
func decodeTurnStepStamp(raw string) turnStepStamp {
	var stamp turnStepStamp
	if raw == "" || raw == "{}" {
		return stamp
	}
	var metadata map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &metadata); err != nil {
		return stamp
	}
	if step := models.StringFromAny(metadata[models.TurnMetaKeyWorkflowStepIDAtStart]); step != "" {
		stamp.stepID = sql.NullString{String: step, Valid: true}
	}
	if id, ok := models.WorkflowEntryIDFromAny(metadata[models.TurnMetaKeyWorkflowStepTransitionIDAtStart]); ok && id > 0 {
		stamp.transitionID = sql.NullInt64{Int64: id, Valid: true}
	}
	stamp.endUnknown, _ = metadata[models.TurnMetaKeyEndUnknown].(bool)
	return stamp
}

// turnEndUnknown also treats older abandoned turns, closed at their own start,
// as having no recorded end.
func turnEndUnknown(marked bool, startedAt, endedAt sql.NullTime) bool {
	return marked || (endedAt.Valid && startedAt.Valid && endedAt.Time.Equal(startedAt.Time))
}
