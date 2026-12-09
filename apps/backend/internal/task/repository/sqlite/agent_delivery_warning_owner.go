package sqlite

import (
	"context"
	"database/sql"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
)

// copilotSkillBudgetWarningOwnerCurrentTx rechecks the session incarnation and
// active runtime owner under the projection transaction's write locks. A
// delayed receipt from a superseded execution must not overwrite the value
// committed by its replacement.
func (r *Repository) copilotSkillBudgetWarningOwnerCurrentTx(
	ctx context.Context,
	tx *sqlx.Tx,
	event *models.AgentDeliveryEvent,
) (bool, error) {
	var incarnationID, taskID, activeExecutionID string
	var generation sql.NullInt64
	var retiring bool
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT ts.queue_incarnation_id, ts.task_id, COALESCE(er.agent_execution_id, ''),
		       hg.generation,
		       EXISTS (SELECT 1 FROM agent_delivery_cleanup_jobs job WHERE job.session_id = ts.id)
		FROM task_sessions ts
		LEFT JOIN executors_running er ON er.session_id = ts.id AND er.task_id = ts.task_id
		LEFT JOIN harness_session_generations hg
		  ON hg.session_id = ts.id AND hg.incarnation_id = ts.queue_incarnation_id
		WHERE ts.id = ?
		ORDER BY (hg.generation IS NULL), hg.generation DESC
		LIMIT 1`), event.SessionID).Scan(
		&incarnationID, &taskID, &activeExecutionID, &generation, &retiring,
	)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if retiring || incarnationID != event.IncarnationID {
		return false, nil
	}
	authenticated := event.TaskID != "" || event.ExecutionID != ""
	if generation.Valid {
		if generation.Int64 != event.HarnessGeneration {
			return false, nil
		}
	} else if authenticated {
		// An authenticated receipt was admitted with a current harness
		// generation. Missing generation evidence means the owner is gone.
		return false, nil
	}
	if event.TaskID != "" && event.TaskID != taskID {
		return false, nil
	}
	// An empty runtime row is a recovered session: the generation still
	// authorizes the stored receipt. A present runtime must be the same
	// execution that admitted the event.
	if event.ExecutionID != "" && activeExecutionID != "" && event.ExecutionID != activeExecutionID {
		return false, nil
	}
	return true, nil
}
