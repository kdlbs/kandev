package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/tracing"
	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const sessionTurnTimingTargetTask = `
	SELECT t.id AS task_id, ts.id AS session_id
	FROM tasks t
	LEFT JOIN task_sessions ts ON ts.task_id = t.id
	WHERE t.workspace_id = ? AND t.id = ?`

const sessionTurnTimingTargetSession = `
	SELECT t.id AS task_id, ts.id AS session_id
	FROM task_sessions ts
	JOIN tasks t ON t.id = ts.task_id
	WHERE t.workspace_id = ? AND ts.id = ?`

// ListSessionTurnTimings reads retained agent turn timing through the session's
// owning task so a transferred task no longer resolves from its old workspace.
// The target visibility check and the bounded turn rows share one read
// statement; lifecycle bookkeeping and private prompt reservations stay behind
// the existing history predicates.
func (r *Repository) ListSessionTurnTimings(
	ctx context.Context,
	filter models.SessionTurnTimingFilter,
) (models.SessionTurnTimingResult, error) {
	ctx, span := tracing.Tracer("kandev-db").Start(ctx, "db.ListSessionTurnTimings")
	defer span.End()

	targetQuery, args, err := sessionTurnTimingTarget(filter)
	if err != nil {
		return models.SessionTurnTimingResult{}, err
	}
	conditions := []string{
		turnHistoryPredicate(r.ro.DriverName(), "turn_row"),
		"NOT (" + turnLifecycleOnlyPredicate(r.ro.DriverName(), "turn_row") + ")",
	}
	if filter.StartedFrom != nil {
		conditions = append(conditions, "turn_row.started_at >= ?")
		args = append(args, sessionTurnTimingSQLBound(r.ro.DriverName(), *filter.StartedFrom))
	}
	if filter.StartedBefore != nil {
		conditions = append(conditions, "turn_row.started_at < ?")
		args = append(args, sessionTurnTimingSQLBound(r.ro.DriverName(), *filter.StartedBefore))
	}
	args = append(args, turnTimingRowLimit(filter.Limit))
	query := fmt.Sprintf(`
WITH scoped_target AS (%s),
timings AS (
	SELECT turn_row.id AS turn_id, turn_row.task_session_id AS session_id,
	       turn_row.started_at, turn_row.completed_at
	FROM scoped_target
	JOIN task_session_turns turn_row ON turn_row.task_session_id = scoped_target.session_id
	WHERE %s
	ORDER BY turn_row.started_at ASC, turn_row.id ASC
	LIMIT ?
),
visible_target AS (
	SELECT EXISTS (SELECT 1 FROM scoped_target) AS visible
)
SELECT visible_target.visible, timings.turn_id, timings.session_id, timings.started_at, timings.completed_at
FROM visible_target
LEFT JOIN timings ON 1=1
ORDER BY timings.started_at ASC, timings.turn_id ASC
`, targetQuery, strings.Join(conditions, "\n\t  AND "))

	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(query), args...)
	if err != nil {
		return models.SessionTurnTimingResult{}, err
	}
	defer func() { _ = rows.Close() }()
	return scanSessionTurnTimings(rows, filter.Limit)
}

func sessionTurnTimingTarget(filter models.SessionTurnTimingFilter) (string, []any, error) {
	if filter.WorkspaceID == "" {
		return "", nil, fmt.Errorf("session turn timing requires an explicit workspace")
	}
	hasTask := filter.TaskID != ""
	hasSession := filter.SessionID != ""
	if hasTask == hasSession {
		return "", nil, fmt.Errorf("session turn timing requires exactly one of task_id or session_id")
	}
	if hasTask {
		return sessionTurnTimingTargetTask, []any{filter.WorkspaceID, filter.TaskID}, nil
	}
	return sessionTurnTimingTargetSession, []any{filter.WorkspaceID, filter.SessionID}, nil
}

func turnTimingRowLimit(limit int) int {
	if limit < 0 {
		return 0
	}
	return limit
}

// sessionTurnTimingSQLBound keeps a sub-microsecond PostgreSQL bound from
// narrowing the documented comparison after pgx truncates it. Rounding up to
// the next representable microsecond preserves an exclusive bound's inclusion
// of the stored microsecond and an inclusive bound's exclusion of it. SQLite
// keeps the original precision, and exactly aligned bounds never move.
func sessionTurnTimingSQLBound(driverName string, value time.Time) time.Time {
	if !dialect.IsPostgres(driverName) || value.Nanosecond()%int(time.Microsecond) == 0 {
		return value
	}
	return value.Truncate(time.Microsecond).Add(time.Microsecond)
}

func scanSessionTurnTimings(rows *sql.Rows, limit int) (models.SessionTurnTimingResult, error) {
	result := models.SessionTurnTimingResult{Items: []models.SessionTurnTiming{}}
	for rows.Next() {
		var (
			visible     bool
			turnID      sql.NullString
			sessionID   sql.NullString
			startedAt   sql.NullTime
			completedAt sql.NullTime
		)
		if err := rows.Scan(&visible, &turnID, &sessionID, &startedAt, &completedAt); err != nil {
			return models.SessionTurnTimingResult{}, err
		}
		result.TargetVisible = result.TargetVisible || visible
		if limit < 1 || !turnID.Valid || !sessionID.Valid || !startedAt.Valid {
			continue
		}
		timing := models.SessionTurnTiming{
			TurnID: turnID.String, SessionID: sessionID.String, StartedAt: startedAt.Time.UTC(),
		}
		if completedAt.Valid {
			completed := completedAt.Time.UTC()
			timing.CompletedAt = &completed
		}
		result.Items = append(result.Items, timing)
	}
	if err := rows.Err(); err != nil {
		return models.SessionTurnTimingResult{}, err
	}
	return result, nil
}
