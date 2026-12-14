package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func selectionHealthColumns(parking string) string {
	return "COALESCE(" + automaticPrimaryRecoveryActionPredicate + ", FALSE), " + parking
}

func validParkingMarker(raw sql.NullString) bool {
	if !raw.Valid {
		return false
	}
	_, ok := models.LoadWorkflowParking(map[string]interface{}{models.SessionMetaKeyWorkflowParking: json.RawMessage(raw.String)})
	return ok
}

// The task lock serializes explicit and automatic primary changes. Lock both
// session rows before changing membership so state writes cannot invalidate the selection.
func (r *Repository) newerLiveSelectionCurrent(ctx context.Context, tx *sqlx.Tx, taskID, primaryID, candidateID string) (bool, error) {
	query := `SELECT ts.id, ts.is_primary, ts.state, COALESCE(ts.error_message,''), ts.started_at, ` +
		selectionHealthColumns(dialect.JSONExtract(r.db.DriverName(), "NULLIF(ts.metadata, '')", models.SessionMetaKeyWorkflowParking)) + ` FROM task_sessions ts WHERE ts.task_id = ? AND ts.id IN (?, ?) ORDER BY ts.id`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += " FOR UPDATE OF ts"
	}
	rows, err := tx.QueryContext(ctx, r.db.Rebind(query), taskID, primaryID, candidateID)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	var primary, candidate *models.TaskSessionSummaryObservation
	for rows.Next() {
		s := &models.TaskSessionSummaryObservation{TaskID: taskID}
		var parking sql.NullString
		if err := rows.Scan(&s.ID, &s.IsPrimary, &s.State, &s.ErrorMessage, &s.StartedAt, &s.NeedsRecovery, &parking); err != nil {
			return false, err
		}
		s.WorkflowParked = validParkingMarker(parking)
		if s.ID == primaryID && s.IsPrimary {
			primary = s
		}
		if s.ID == candidateID && !s.IsPrimary {
			candidate = s
		}
	}
	return primary != nil && primary.CanReplaceDefault(candidate), rows.Err()
}
