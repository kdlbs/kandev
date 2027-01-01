package sqlite

import (
	"context"
	"encoding/json"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

func (r *Repository) validateTransferRuleProfiles(ctx context.Context, tx *sqlx.Tx, stepID string, hasProfiles bool) error {
	var raw string
	if err := tx.GetContext(ctx, &raw, r.db.Rebind("SELECT COALESCE(events,'') FROM workflow_steps WHERE id=?"), stepID); err != nil {
		return err
	}
	var events wfmodels.StepEvents
	if raw == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(raw), &events); err != nil {
		return err
	}
	for _, a := range events.OnEnter {
		if a.Type != wfmodels.OnEnterSelectAgentProfile {
			continue
		}
		rules, err := wfmodels.ParseAgentRules(a, false)
		if err != nil {
			return err
		}
		for _, rule := range rules {
			if !hasProfiles {
				return repoerrors.NewTaskTransferConflict(repoerrors.TaskTransferProfileMappingRequired, "cannot verify agent rule profile")
			}
			if err := r.validateSharedTransferProfile(ctx, tx, rule.AgentProfileID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *Repository) remapTransferInitialStep(ctx context.Context, tx *sqlx.Tx, cmd models.TaskTransferCommand, destination string) error {
	var raw string
	if err := tx.GetContext(ctx, &raw, r.db.Rebind("SELECT COALESCE(metadata,'') FROM tasks WHERE id=?"), cmd.TaskID); err != nil {
		return err
	}
	var metadata map[string]any
	if raw == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(raw), &metadata); err != nil {
		return err
	}
	initial, ok := models.LoadWorkflowInitialAgent(metadata)
	if !ok {
		return nil
	}
	if initial.WorkflowStepID != cmd.ExpectedSourceStepID {
		names := make(transferStepNames)
		source, err := r.transferStepReferences(ctx, tx, cmd.ExpectedSourceWorkflowID, names)
		if err != nil {
			return err
		}
		target, err := r.transferStepReferences(ctx, tx, cmd.DestinationWorkflowID, names)
		if err != nil {
			return err
		}
		destination = ""
		for id, name := range target {
			if name == source[initial.WorkflowStepID] {
				destination = id
				break
			}
		}
		if destination == "" {
			return nil
		}
	}
	initial.WorkflowStepID = destination
	return r.setWorkflowInitialAgentTx(ctx, tx, cmd.TaskID, initial)
}
