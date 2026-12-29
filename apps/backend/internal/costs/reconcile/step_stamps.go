package reconcile

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/common/usagecorrection"
	internaldb "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
)

// correctionStepStamp is the destination turn's step ownership for one add or
// move entry. It is stored beside the receipt, outside the reviewed payload.
type correctionStepStamp struct {
	StepID       string `json:"step_id,omitempty"`
	TransitionID int64  `json:"transition_id,omitempty"`
}

// writeCorrectionStepStampsTx records step_stamps parallel to the payload.
// A failed lookup leaves the stamp empty and never blocks the repair.
func writeCorrectionStepStampsTx(
	ctx context.Context, tx *sqlx.Tx, correctionID string, entries []usagecorrection.Entry,
) error {
	present, err := internaldb.ColumnExistsContext(ctx, tx, "task_usage_corrections", "step_stamps")
	if err != nil || !present {
		return nil
	}
	stamps := make([]*correctionStepStamp, len(entries))
	for index, entry := range entries {
		if (entry.Kind == entryKindAdd || entry.Kind == entryKindMove) && entry.TurnID != "" {
			stamps[index] = turnCorrectionStamp(ctx, tx, entry.TurnID)
		}
	}
	encoded, err := json.Marshal(stamps)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(
		`UPDATE task_usage_corrections SET step_stamps = ? WHERE correction_id = ?`), string(encoded), correctionID)
	return err
}

func turnCorrectionStamp(ctx context.Context, tx *sqlx.Tx, turnID string) *correctionStepStamp {
	var raw sql.NullString
	if err := tx.QueryRowxContext(ctx, tx.Rebind(
		`SELECT metadata FROM task_session_turns WHERE id = ?`), turnID).Scan(&raw); err != nil {
		return nil
	}
	var metadata map[string]any
	if err := json.Unmarshal([]byte(raw.String), &metadata); err != nil {
		return nil
	}
	stamp := correctionStepStamp{StepID: models.StringFromAny(metadata[models.TurnMetaKeyWorkflowStepIDAtStart])}
	if id, ok := models.WorkflowEntryIDFromAny(metadata[models.TurnMetaKeyWorkflowStepTransitionIDAtStart]); ok {
		stamp.TransitionID = id
	}
	if stamp.StepID == "" && stamp.TransitionID == 0 {
		return nil
	}
	return &stamp
}
