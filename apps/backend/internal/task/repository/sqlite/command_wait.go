package sqlite

import (
	"context"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

func (r *Repository) CommandWaitSessions(ctx context.Context) ([]string, error) {
	var ids []string
	// Facts are encoded by CommandFact.Encode on both database engines.
	err := r.ro.SelectContext(ctx, &ids, `SELECT DISTINCT session_id FROM task_session_background_runs
 WHERE command_wait_json IS NOT NULL AND command_wait_json NOT LIKE '%"phase":"retired"%'
 AND command_wait_json NOT LIKE '%"phase":"consumed"%'
 AND command_wait_json NOT LIKE '%"phase":"manual"%'`)
	return ids, err
}
func (r *Repository) CommandWaitRuns(ctx context.Context, id string) ([]models.BackgroundRun, error) {
	var runs []models.BackgroundRun
	err := r.ro.SelectContext(ctx, &runs, r.ro.Rebind("SELECT id, workload_id, session_id, command_wait_json FROM task_session_background_runs WHERE session_id=? AND command_wait_json IS NOT NULL ORDER BY workload_id, id"), id)
	return runs, err
}

// Compare the full fact so retirement or expiry cannot replace a concurrent exit.
func (r *Repository) UpdateCommandFact(ctx context.Context, run models.BackgroundRun, f models.CommandFact) (bool, error) {
	result, err := r.db.ExecContext(ctx, r.db.Rebind("UPDATE task_session_background_runs SET command_wait_json=? WHERE session_id=? AND id=? AND command_wait_json=?"), f.Encode(), run.SessionID, run.ID, run.CommandWaitJSON)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

// carryCommandCompletion binds a shell to the entry created by its own
// verified turn. The move and fact update must be visible together to
// readers racing the final ACP response and native shell exit.
func (r *Repository) carryCommandCompletion(ctx context.Context, tx stepTransitionTx, in stepTransitionInput, entry int64, sessionID, turn string) error {
	query := `SELECT id, command_wait_json FROM task_session_background_runs
 WHERE session_id=? AND command_wait_json IS NOT NULL AND command_wait_json NOT LIKE '%"phase":"retired"%'
 AND command_wait_json NOT LIKE '%"phase":"consumed"%' ORDER BY id`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += forUpdateClause
	}
	rows, err := tx.QueryContext(ctx, r.db.Rebind(query), sessionID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	var updates []models.BackgroundRun
	for rows.Next() {
		var run models.BackgroundRun
		if err := rows.Scan(&run.ID, &run.CommandWaitJSON); err != nil {
			return err
		}
		fact, ok := run.CommandFact()
		if !ok || fact.Turn != turn || fact.Step != in.fromWorkflowStepID || fact.Phase == "manual" {
			continue
		}
		updates = append(updates, run)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(updates) == 0 {
		return nil
	}
	var previous int64
	if err := tx.QueryRowContext(ctx, r.db.Rebind("SELECT COALESCE(MAX(id),0) FROM task_step_transitions WHERE task_id=? AND id<?"), in.taskID, entry).Scan(&previous); err != nil {
		return err
	}
	for _, run := range updates {
		fact, _ := run.CommandFact()
		if fact.Entry != previous {
			continue
		}
		fact.Step, fact.Entry = in.toWorkflowStepID, entry
		if _, err := tx.ExecContext(ctx, r.db.Rebind("UPDATE task_session_background_runs SET command_wait_json=? WHERE session_id=? AND id=?"), fact.Encode(), sessionID, run.ID); err != nil {
			return err
		}
	}
	return nil
}
