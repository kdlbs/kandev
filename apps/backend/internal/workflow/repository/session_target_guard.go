package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/workflow/models"
)

// requireStepReferences rechecks, inside the write transaction, that the steps
// named by step's session target and pull source still exist in its workflow.
// Callers that write a whole workflow in any order validate the complete set
// first and pass require=false.
func requireStepReferences(ctx context.Context, tx *sqlx.Tx, step *models.WorkflowStep, require bool) error {
	if !require {
		return nil
	}
	if target := step.SessionTarget; target != nil && target.Kind == models.WorkflowSessionTargetStep {
		if err := requireStepInWorkflow(ctx, tx, step.WorkflowID, target.StepID); err != nil {
			return fmt.Errorf("session_target is invalid: %w", err)
		}
	}
	if step.PullFromStepID != "" {
		if err := requireStepInWorkflow(ctx, tx, step.WorkflowID, step.PullFromStepID); err != nil {
			return fmt.Errorf("pull_from_step_id is invalid: %w", err)
		}
	}
	return nil
}

func requireStepInWorkflow(ctx context.Context, tx *sqlx.Tx, workflowID, stepID string) error {
	var id string
	err := tx.GetContext(ctx, &id, tx.Rebind(`SELECT id FROM workflow_steps WHERE id = ? AND workflow_id = ?`), stepID, workflowID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: %s", models.ErrWorkflowStepNotFound, stepID)
	}
	return err
}

// DeleteStepWithReferences deletes a step and the transition and pull
// references to it in one transaction. It refuses, without changing anything,
// while another step in the workflow uses the step as its session target.
func (r *Repository) DeleteStepWithReferences(ctx context.Context, workflowID, stepID string) error {
	tx, err := r.db.BeginTxx(ctx, r.officeCompletionTxOptions())
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockOfficeEligibilityScopes(ctx, tx.Tx, nil, []string{stepID}, []string{workflowID}); err != nil {
		return err
	}
	steps, err := r.listStepsTx(ctx, tx, workflowID)
	if err != nil {
		return err
	}
	for _, step := range steps {
		target := step.SessionTarget
		if target != nil && target.Kind == models.WorkflowSessionTargetStep && target.StepID == stepID {
			return fmt.Errorf("%w: step %q is the session target of %q", models.ErrWorkflowStepIsSessionTarget, stepID, step.ID)
		}
	}
	now := time.Now().UTC()
	for _, step := range steps {
		if step.ID == stepID || !clearStepReferences(step, stepID) {
			continue
		}
		events, err := json.Marshal(step.Events)
		if err != nil {
			return fmt.Errorf("failed to marshal events: %w", err)
		}
		if _, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE workflow_steps SET events = ?, pull_from_step_id = ?, updated_at = ? WHERE id = ?`),
			string(events), step.PullFromStepID, now, step.ID); err != nil {
			return fmt.Errorf("failed to clear step reference from step %s: %w", step.ID, err)
		}
	}
	if err := r.deleteStepTx(ctx, tx.Tx, stepID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) listStepsTx(ctx context.Context, tx *sqlx.Tx, workflowID string) ([]*models.WorkflowStep, error) {
	rows, err := tx.QueryContext(ctx, tx.Rebind(`SELECT `+stepSelectColumns+` FROM workflow_steps WHERE workflow_id = ? ORDER BY position, id`), workflowID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return r.scanSteps(rows)
}
