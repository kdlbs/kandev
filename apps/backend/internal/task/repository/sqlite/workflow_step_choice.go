package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/completion"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type workflowStepChoiceEditKey struct{}

func withWorkflowStepChoiceEdit(ctx context.Context, edit *models.WorkflowStepChoiceEdit) context.Context {
	if edit == nil {
		return ctx
	}
	return context.WithValue(ctx, workflowStepChoiceEditKey{}, edit)
}

func workflowStepChoiceEditFromContext(ctx context.Context) *models.WorkflowStepChoiceEdit {
	edit, _ := ctx.Value(workflowStepChoiceEditKey{}).(*models.WorkflowStepChoiceEdit)
	return edit
}

// UpdateTaskWithWorkflowStepChoiceAdmissionAndState commits a move together
// with its single-step agent choice edit, after comparing the validated
// routing inputs against the locked rows.
func (r *Repository) UpdateTaskWithWorkflowStepChoiceAdmissionAndState(
	ctx context.Context,
	task *models.Task,
	sourceStepID string,
	targetStepID string,
	limit int,
	admittedState *v1.TaskState,
	queueExitPending bool,
	expectedWorkflowID string,
	admission *completion.Admission,
	edit *models.WorkflowStepChoiceEdit,
) (bool, error) {
	if edit == nil {
		return false, fmt.Errorf("workflow step choice edit is required")
	}
	ctx = withWorkflowStepChoiceEdit(ctx, edit)
	admitted, _, err := r.updateTaskWithWorkflowStepAdmission(
		ctx, task, sourceStepID, targetStepID, limit, admittedState, queueExitPending,
		"", expectedWorkflowID, nil, nil, nil, false, admission,
	)
	return admitted, err
}

func (r *Repository) lockWorkflowRowForChoiceTx(ctx context.Context, tx *sql.Tx, workflowID string) error {
	query := `SELECT id FROM workflows WHERE id = ?`
	if dialect.IsPostgres(r.db.DriverName()) {
		query += ` FOR UPDATE`
	}
	var id string
	err := tx.QueryRowContext(ctx, r.db.Rebind(query), workflowID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return repoerrors.ErrWorkflowStepRoutingConflict
	}
	return err
}

// applyWorkflowStepChoiceEditTx compares the routing inputs validated before
// the move with the locked rows, then applies the edit to the stored choices.
func (r *Repository) applyWorkflowStepChoiceEditTx(
	ctx context.Context, tx *sql.Tx, task *models.Task,
	actualWorkflowID, actualSourceStepID, targetStepID string,
) error {
	edit := workflowStepChoiceEditFromContext(ctx)
	if edit == nil {
		return nil
	}
	if actualWorkflowID != edit.ExpectedTaskWorkflowID || actualSourceStepID != edit.ExpectedTaskStepID ||
		task.WorkflowID != edit.WorkflowID || targetStepID != edit.TargetStepID {
		return repoerrors.ErrWorkflowStepRoutingConflict
	}
	if err := r.checkChoiceDestinationTx(ctx, tx, edit); err != nil {
		return err
	}
	current, err := r.checkChoiceTaskTx(ctx, tx, task.ID, edit)
	if err != nil {
		return err
	}
	next, err := models.SetWorkflowStepChoice(
		current, edit.WorkflowID, edit.TargetStepID, edit.SourceProfileID, edit.ChosenProfileID,
	)
	if err != nil {
		return err
	}
	task.WorkflowAgentOverrides = next
	return nil
}

// checkChoiceDestinationTx returns a routing conflict when the destination's
// profile, session target, or workflow default changed after validation.
func (r *Repository) checkChoiceDestinationTx(
	ctx context.Context, tx *sql.Tx, edit *models.WorkflowStepChoiceEdit,
) error {
	var defaultProfileID, stepProfileID string
	var sessionTarget sql.NullString
	err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT COALESCE(w.agent_profile_id, ''), COALESCE(s.agent_profile_id, ''), s.session_target
		FROM workflow_steps s
		JOIN workflows w ON w.id = s.workflow_id
		WHERE s.id = ? AND s.workflow_id = ?
	`), edit.TargetStepID, edit.WorkflowID).Scan(&defaultProfileID, &stepProfileID, &sessionTarget)
	if errors.Is(err, sql.ErrNoRows) {
		return repoerrors.ErrWorkflowStepRoutingConflict
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(defaultProfileID) != strings.TrimSpace(edit.ExpectedWorkflowDefaultID) ||
		strings.TrimSpace(stepProfileID) != strings.TrimSpace(edit.ExpectedStepProfileID) ||
		!sameJSONText(sessionTarget.String, sessionTarget.Valid, edit.ExpectedSessionTargetJSON) {
		return repoerrors.ErrWorkflowStepRoutingConflict
	}
	return nil
}

// checkChoiceTaskTx returns the task's stored choices, or a routing conflict
// when its position, pinned record, or saved destination choice changed.
func (r *Repository) checkChoiceTaskTx(
	ctx context.Context, tx *sql.Tx, taskID string, edit *models.WorkflowStepChoiceEdit,
) (*models.WorkflowAgentOverrides, error) {
	var storedSnapshot, storedOverrides sql.NullString
	var storedWorkflowID, storedStepID string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT COALESCE(workflow_id, ''), COALESCE(workflow_step_id, ''),
			workflow_profile_snapshot, workflow_agent_overrides
		FROM tasks WHERE id = ?
	`), taskID).Scan(&storedWorkflowID, &storedStepID, &storedSnapshot, &storedOverrides); err != nil {
		return nil, err
	}
	if storedWorkflowID != edit.ExpectedTaskWorkflowID || storedStepID != edit.ExpectedTaskStepID ||
		!sameSnapshot(storedSnapshot, edit.ExpectedSnapshot) {
		return nil, repoerrors.ErrWorkflowStepRoutingConflict
	}
	current, err := models.DecodeWorkflowAgentOverrides(storedOverrides.String)
	if err != nil {
		return nil, err
	}
	if !savedChoiceMatches(current, edit) {
		return nil, repoerrors.ErrWorkflowStepRoutingConflict
	}
	return current, nil
}

func savedChoiceMatches(current *models.WorkflowAgentOverrides, edit *models.WorkflowStepChoiceEdit) bool {
	binding, present := current.BindingFor(edit.WorkflowID, edit.TargetStepID)
	if present != edit.ExpectedSavedChoice {
		return false
	}
	return !present ||
		(strings.TrimSpace(binding.SourceProfileID) == strings.TrimSpace(edit.ExpectedSavedSourceID) &&
			strings.TrimSpace(binding.ReplacementProfileID) == strings.TrimSpace(edit.ExpectedSavedReplacementID))
}

func sameSnapshot(stored sql.NullString, expected string) bool {
	storedText := ""
	if stored.Valid {
		if snapshot, err := models.DecodeWorkflowProfileSnapshot(stored.String); err == nil && snapshot != nil {
			if encoded, err := models.EncodeWorkflowProfileSnapshot(snapshot); err == nil {
				storedText = encoded
			}
		} else if strings.TrimSpace(stored.String) != "" && strings.TrimSpace(stored.String) != "null" {
			return false
		}
	}
	expectedText := strings.TrimSpace(expected)
	if expectedText != "" {
		snapshot, err := models.DecodeWorkflowProfileSnapshot(expectedText)
		if err != nil || snapshot == nil {
			return false
		}
		encoded, err := models.EncodeWorkflowProfileSnapshot(snapshot)
		if err != nil {
			return false
		}
		expectedText = encoded
	}
	return storedText == expectedText
}

func sameJSONText(raw string, valid bool, expected string) bool {
	canonical := func(value string) (string, bool) {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" || trimmed == "null" {
			return "", true
		}
		var decoded interface{}
		if err := json.Unmarshal([]byte(trimmed), &decoded); err != nil {
			return "", false
		}
		encoded, err := json.Marshal(decoded)
		if err != nil {
			return "", false
		}
		return string(encoded), true
	}
	storedValue := raw
	if !valid {
		storedValue = ""
	}
	storedCanonical, ok := canonical(storedValue)
	if !ok {
		return false
	}
	expectedCanonical, ok := canonical(expected)
	if !ok {
		return false
	}
	return storedCanonical == expectedCanonical
}
