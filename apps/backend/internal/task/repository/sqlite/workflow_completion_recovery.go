package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

type workflowCompletionEvaluationScanner interface {
	Scan(dest ...any) error
}

func scanWorkflowCompletionEvaluation(scanner workflowCompletionEvaluationScanner) (*models.WorkflowCompletionEvaluation, error) {
	var value models.WorkflowCompletionEvaluation
	var candidateUpdatedAt, policyUpdatedAt, startedAt, retryAt, deadline sql.NullTime
	err := scanner.Scan(
		&value.TaskID, &value.WorkspaceID, &value.WorkflowID, &value.StepID, &value.Version, &value.State,
		&value.Reason, &value.Expected, &value.Observed, &value.Action, &value.SafeURL, &value.EntryID,
		&value.OwnerEpoch, &value.OwnerSessionID, &value.OwnerTurnID, &value.Cause, &value.SelectedCandidateID, &value.CandidateID, &candidateUpdatedAt,
		&value.CandidateHeadSHA, &value.CandidateBaseSHA, &value.CandidateGeneration, &policyUpdatedAt,
		&value.PolicyGeneration, &value.CorrectionSequence, &value.ProofID, &value.TransitionID,
		&value.Evaluations, &startedAt, &retryAt, &deadline, &value.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	value.CandidateUpdatedAt = nullableWorkflowTime(candidateUpdatedAt)
	value.PolicyUpdatedAt = nullableWorkflowTime(policyUpdatedAt)
	value.StartedAt = nullableWorkflowTime(startedAt)
	value.RetryAt = nullableWorkflowTime(retryAt)
	value.Deadline = nullableWorkflowTime(deadline)
	return &value, nil
}

func nullableWorkflowTime(value sql.NullTime) time.Time {
	if !value.Valid {
		return time.Time{}
	}
	return value.Time.UTC()
}

// GetWorkflowCompletionOperationForVersion returns the operation that created
// the current reserved intent version, if one exists.
func (r *Repository) GetWorkflowCompletionOperationForVersion(
	ctx context.Context,
	taskID string,
	resultVersion int64,
) (string, error) {
	if strings.TrimSpace(taskID) == "" || resultVersion <= 0 {
		return "", nil
	}
	var operationID string
	err := r.ro.QueryRowxContext(ctx, r.ro.Rebind(`
		SELECT operation_id FROM task_workflow_completion_operations
		WHERE task_id = ? AND result_version = ?
		ORDER BY created_at DESC LIMIT 1
	`), taskID, resultVersion).Scan(&operationID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return operationID, err
}

// ListDueWorkflowCompletionIntents returns reserved or blocked automatic
// completion intents whose persisted retry boundary has arrived.
func (r *Repository) ListDueWorkflowCompletionIntents(
	ctx context.Context,
	now time.Time,
	limit int,
) ([]*models.WorkflowCompletionEvaluation, error) {
	if now.IsZero() || limit <= 0 {
		return nil, nil
	}
	rows, err := r.db.QueryxContext(ctx, r.db.Rebind(`
		SELECT task_id, workspace_id, workflow_id, step_id, version, state, reason, expected, observed,
		       action, safe_url, entry_id, owner_epoch, owner_session_id, owner_turn_id, cause, selected_candidate_id, candidate_id,
		       candidate_updated_at, candidate_head_sha, candidate_base_sha, candidate_generation,
		       policy_updated_at, policy_generation, correction_sequence, proof_id, transition_id,
		       evaluations, started_at, retry_at, deadline, updated_at
		FROM task_workflow_completions
		WHERE (state = ? AND (retry_at IS NULL OR retry_at <= ?))
		   OR (state = ? AND retry_at IS NOT NULL AND retry_at <= ?)
		   OR (state IN (?, ?) AND (deadline IS NULL OR deadline <= ?))
		ORDER BY COALESCE(retry_at, deadline, updated_at), task_id LIMIT ?
	`), models.WorkflowCompletionStateReserved, now.UTC(),
		models.WorkflowCompletionStateBlocked, now.UTC(),
		models.WorkflowCompletionStateChecking, models.WorkflowCompletionStateReady, now.UTC(),
		limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var intents []*models.WorkflowCompletionEvaluation
	for rows.Next() {
		value, scanErr := scanWorkflowCompletionEvaluation(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		intents = append(intents, value)
	}
	return intents, rows.Err()
}
