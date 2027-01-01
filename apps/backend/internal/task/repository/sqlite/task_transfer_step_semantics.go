package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

// transferStepReferencePrefix marks a step reference rewritten to the
// referenced step's name, so template copies that mint new step IDs compare
// equal.
const transferStepReferencePrefix = "step-name:"

// TaskTransferCompatibleSteps lists, for each workflow of the destination
// workspace that has steps, the steps whose lane semantics equal the task's
// current lane, in workflow order. The result is advisory: TransferTask
// revalidates equivalence under its own locks.
func (r *Repository) TaskTransferCompatibleSteps(
	ctx context.Context, taskID, sourceWorkspaceID, destinationWorkspaceID string,
) (map[string][]string, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var sourceStepID string
	if err := tx.GetContext(ctx, &sourceStepID, r.db.Rebind(`
		SELECT workflow_step_id FROM tasks WHERE id = ? AND workspace_id = ?`), taskID, sourceWorkspaceID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, repoerrors.ErrTaskNotFound
		}
		return nil, err
	}
	names := transferStepNames{}
	source, err := r.readTransferStepSemantics(ctx, tx, sourceStepID, names)
	if err != nil {
		return nil, err
	}
	var steps []struct {
		ID         string `db:"id"`
		WorkflowID string `db:"workflow_id"`
	}
	if err := tx.SelectContext(ctx, &steps, r.db.Rebind(`
		SELECT s.id, s.workflow_id FROM workflow_steps s JOIN workflows w ON w.id = s.workflow_id
		WHERE w.workspace_id = ? ORDER BY s.workflow_id, s.position, s.id`), destinationWorkspaceID); err != nil {
		return nil, err
	}
	compatible := make(map[string][]string)
	for _, step := range steps {
		if _, seen := compatible[step.WorkflowID]; !seen {
			compatible[step.WorkflowID] = []string{}
		}
		destination, err := r.readTransferStepSemantics(ctx, tx, step.ID, names)
		if err != nil {
			return nil, err
		}
		if destination != source {
			continue
		}
		equal, err := r.transferStepParticipantsEquivalent(ctx, tx, sourceStepID, step.ID)
		if err != nil {
			return nil, err
		}
		if equal {
			compatible[step.WorkflowID] = append(compatible[step.WorkflowID], step.ID)
		}
	}
	return compatible, nil
}

// transferStepNames caches, per workflow, the step-reference map used to
// normalize lane settings, so one read normalizes many steps of a workflow
// with a single sibling query.
type transferStepNames map[string]map[string]string

// readTransferStepSemantics reads the lane settings that transfer equivalence
// compares, with workflow-local step references normalized.
func (r *Repository) readTransferStepSemantics(
	ctx context.Context, tx *sqlx.Tx, stepID string, names transferStepNames,
) (transferStepSemantics, error) {
	var row struct {
		WorkflowID string `db:"workflow_id"`
		transferStepSemantics
	}
	err := tx.GetContext(ctx, &row, r.db.Rebind(`
		SELECT s.workflow_id, COALESCE(s.prompt, '') AS prompt, COALESCE(w.prompt, '') AS workflow_prompt,
			COALESCE(s.events, '') AS events,
			COALESCE(NULLIF(s.agent_profile_id, ''), w.agent_profile_id, '') AS effective_agent_profile_id,
			COALESCE(s.stage_type, 'custom') AS stage_type,
			COALESCE((SELECT p.name FROM workflow_steps p WHERE p.id = s.pull_from_step_id), '') AS pull_from_name,
			COALESCE(s.allow_manual_move, 1) AS allow_manual_move, COALESCE(s.is_start_step, 0) AS is_start_step,
			COALESCE(s.auto_archive_after_hours, 0) AS auto_archive_after_hours,
			COALESCE(s.auto_advance_requires_signal, 0) AS auto_advance_requires_signal,
			COALESCE(s.cancel_triggers_turn_complete, 0) AS cancel_triggers_turn_complete,
			COALESCE(s.wip_limit, 0) AS wip_limit,
			COALESCE(s.profile_session_start_policy, 'reuse') AS profile_session_start_policy,
			COALESCE(s.profile_session_end_policy, 'park') AS profile_session_end_policy,
			COALESCE(s.disable_unclassified_fallback, 0) AS disable_unclassified_fallback,
			COALESCE(s.complete_task_on_enter, 0) AS complete_task_on_enter,
			COALESCE(s.session_target, '') AS session_target,
			COALESCE(s.completion_conditions, '') AS completion_conditions,
			COALESCE(s.early_stop, '') AS early_stop
		FROM workflow_steps s JOIN workflows w ON w.id = s.workflow_id WHERE s.id = ?`), stepID)
	if err != nil {
		return row.transferStepSemantics, taskTransferConflict(err, repoerrors.TaskTransferDestinationUnavailable, "lane unavailable")
	}
	references, err := r.transferStepReferences(ctx, tx, row.WorkflowID, names)
	if err != nil {
		return row.transferStepSemantics, err
	}
	step := row.transferStepSemantics
	step.Events = normalizeTransferStepEvents(step.Events, references)
	step.SessionTarget = normalizeTransferSessionTarget(step.SessionTarget, references)
	step.CompletionConditions = normalizeTransferCompletionConditions(step.CompletionConditions)
	step.EarlyStop = normalizeTransferEarlyStop(step.EarlyStop)
	return step, nil
}

func normalizeTransferCompletionConditions(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	var conditions wfmodels.CompletionConditions
	if err := json.Unmarshal([]byte(raw), &conditions); err != nil {
		return raw
	}
	if err := conditions.Validate(); err != nil {
		return raw
	}
	canonical, err := json.Marshal(conditions)
	if err != nil {
		return raw
	}
	return string(canonical)
}

func normalizeTransferEarlyStop(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	var policy wfmodels.EarlyStopPolicy
	if err := json.Unmarshal([]byte(raw), &policy); err != nil {
		return raw
	}
	if err := policy.Validate(); err != nil {
		return raw
	}
	canonical, err := json.Marshal(policy)
	if err != nil {
		return raw
	}
	return string(canonical)
}

// transferStepReferences maps a workflow's step IDs to name-based references,
// so lane settings normalized with it collapse every unset session target
// encoding (SQL NULL, empty text, JSON null) and compare step references by
// name. A name shared by several steps of one workflow keeps its raw IDs, and
// unparseable values stay raw, so both only match byte-identical values.
func (r *Repository) transferStepReferences(
	ctx context.Context, tx *sqlx.Tx, workflowID string, names transferStepNames,
) (map[string]string, error) {
	if references, cached := names[workflowID]; cached {
		return references, nil
	}
	var siblings []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	if err := tx.SelectContext(ctx, &siblings, r.db.Rebind(`
		SELECT id, name FROM workflow_steps WHERE workflow_id = ?`), workflowID); err != nil {
		return nil, err
	}
	counts := make(map[string]int, len(siblings))
	for _, sibling := range siblings {
		counts[sibling.Name]++
	}
	references := make(map[string]string, len(siblings))
	for _, sibling := range siblings {
		if counts[sibling.Name] == 1 {
			references[sibling.ID] = transferStepReferencePrefix + sibling.Name
		}
	}
	names[workflowID] = references
	return references, nil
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
