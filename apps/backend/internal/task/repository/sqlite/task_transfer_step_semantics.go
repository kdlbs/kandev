package sqlite

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jmoiron/sqlx"

	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

// transferStepReferencePrefix marks a step reference rewritten to the
// referenced step's name, so template copies that mint new step IDs compare
// equal.
const transferStepReferencePrefix = "step-name:"

// normalizeTransferStepReferences rewrites workflow-local step IDs in events
// and the session target to step names, and collapses every unset session
// target encoding (SQL NULL, empty text, JSON null) to the empty string.
// A name shared by several steps of one workflow keeps its raw IDs, and
// unparseable values stay raw, so both only match byte-identical values.
func (r *Repository) normalizeTransferStepReferences(
	ctx context.Context, tx *sqlx.Tx, stepID string, step *transferStepSemantics,
) error {
	var siblings []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	if err := tx.SelectContext(ctx, &siblings, r.db.Rebind(`
		SELECT id, name FROM workflow_steps
		WHERE workflow_id = (SELECT workflow_id FROM workflow_steps WHERE id = ?)`), stepID); err != nil {
		return err
	}
	counts := make(map[string]int, len(siblings))
	for _, sibling := range siblings {
		counts[sibling.Name]++
	}
	names := make(map[string]string, len(siblings))
	for _, sibling := range siblings {
		if counts[sibling.Name] == 1 {
			names[sibling.ID] = transferStepReferencePrefix + sibling.Name
		}
	}
	step.Events = normalizeTransferStepEvents(step.Events, names)
	step.SessionTarget = normalizeTransferSessionTarget(step.SessionTarget, names)
	return nil
}

func normalizeTransferStepEvents(raw string, names map[string]string) string {
	var events wfmodels.StepEvents
	if strings.TrimSpace(raw) != "" {
		if err := json.Unmarshal([]byte(raw), &events); err != nil {
			return raw
		}
	}
	normalized, err := json.Marshal(wfmodels.RemapStepEvents(events, names))
	if err != nil {
		return raw
	}
	return string(normalized)
}

func normalizeTransferSessionTarget(raw string, names map[string]string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	var target *wfmodels.WorkflowSessionTarget
	if err := json.Unmarshal([]byte(raw), &target); err != nil {
		return raw
	}
	if target == nil {
		return ""
	}
	normalized, err := json.Marshal(wfmodels.RemapWorkflowSessionTarget(target, names))
	if err != nil {
		return raw
	}
	return string(normalized)
}
