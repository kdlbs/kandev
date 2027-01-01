package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

func encodeWorkflowEarlyStop(policy *wfmodels.EarlyStopPolicy) (any, error) {
	if policy == nil {
		return nil, nil
	}
	if err := policy.Validate(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(policy)
	if err != nil {
		return nil, fmt.Errorf("marshal workflow early stop policy: %w", err)
	}
	return string(data), nil
}

var (
	ErrWorkflowCompletionVersionConflict = repoerrors.ErrWorkflowCompletionVersionConflict
	ErrWorkflowCompletionRateLimited     = models.ErrWorkflowCompletionRateLimited
	ErrWorkflowCompletionDestinationFull = errors.New("workflow completion destination is full")
)

const (
	workflowCompletionEvaluationLimit  = models.WorkflowCompletionEvaluationLimit
	workflowCompletionEvaluationWindow = models.WorkflowCompletionEvaluationWindow
)

func (r *Repository) GetWorkflowCompletionEvaluation(
	ctx context.Context,
	taskID string,
) (*models.WorkflowCompletionEvaluation, error) {
	value, err := scanWorkflowCompletionEvaluation(r.db.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT task_id, workspace_id, workflow_id, step_id, version, state, reason, expected, observed,
		       action, safe_url, entry_id, owner_epoch, owner_session_id, owner_turn_id, cause, selected_candidate_id, candidate_id,
		       candidate_updated_at, candidate_head_sha, candidate_base_sha, candidate_generation,
	       policy_updated_at, policy_generation, correction_sequence, proof_id, transition_id,
	       evaluations, started_at, retry_at, deadline, updated_at
		FROM task_workflow_completions WHERE task_id = ?`), taskID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return value, err
}

// GetCurrentWorkflowCompletionEvaluation returns the evaluation only while the
// task is still on the workflow step visit that produced it.
func (r *Repository) GetCurrentWorkflowCompletionEvaluation(
	ctx context.Context,
	taskID string,
) (*models.WorkflowCompletionEvaluation, error) {
	value, err := r.GetWorkflowCompletionEvaluation(ctx, taskID)
	if err != nil || value == nil {
		return nil, err
	}
	workflowID, stepID, entryID, err := r.GetTaskWorkflowStepEntry(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if value.WorkflowID != workflowID || value.StepID != stepID || value.EntryID != entryID {
		return nil, nil
	}
	return value, nil
}

func (r *Repository) ListWorkflowCompletionLinks(
	ctx context.Context,
	taskID, workspaceID string,
) ([]models.WorkflowCompletionLinkChoice, error) {
	rows, err := r.db.QueryxContext(ctx, r.db.Rebind(`
		SELECT id, owner, repo, pr_number
		FROM github_task_prs
		WHERE task_id = ? AND workspace_id = ? AND detached_at IS NULL AND LOWER(state) = 'open'
		ORDER BY owner, repo, pr_number, id
	`), taskID, workspaceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	links := make([]models.WorkflowCompletionLinkChoice, 0)
	for rows.Next() {
		var link models.WorkflowCompletionLinkChoice
		var owner, repository string
		var number int
		if err := rows.Scan(&link.ID, &owner, &repository, &number); err != nil {
			return nil, err
		}
		link.Label = fmt.Sprintf("%s/%s#%d", strings.TrimSpace(owner), strings.TrimSpace(repository), number)
		links = append(links, link)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return links, nil
}

func (r *Repository) RequestWorkflowCompletion(
	ctx context.Context,
	request models.WorkflowCompletionRequest,
) (*models.WorkflowCompletionRequestResult, error) {
	if !workflowCompletionRequestIdentityValid(request) {
		return nil, errors.New("workflow completion request identity is incomplete")
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, request.TaskID); err != nil {
		return nil, err
	}
	if err := r.validateWorkflowCompletionRequestWorkspaceTx(ctx, tx, request); err != nil {
		return nil, err
	}
	if replay, found, err := r.workflowCompletionRequestReplayTx(ctx, tx, request); err != nil || found {
		return replay, err
	}
	current, err := r.workflowCompletionRequestEvaluationTx(ctx, tx, request)
	if err != nil {
		return nil, err
	}
	return r.reserveWorkflowCompletionRequestTx(ctx, tx, request, current)
}

func workflowCompletionRequestIdentityValid(request models.WorkflowCompletionRequest) bool {
	return strings.TrimSpace(request.TaskID) != "" && strings.TrimSpace(request.WorkspaceID) != "" &&
		strings.TrimSpace(request.OperationID) != "" && strings.TrimSpace(request.PayloadDigest) != "" && request.ExpectedVersion > 0
}

func (r *Repository) validateWorkflowCompletionRequestWorkspaceTx(
	ctx context.Context,
	tx *sqlx.Tx,
	request models.WorkflowCompletionRequest,
) error {
	var workspaceID string
	err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT workspace_id FROM tasks WHERE id = ?`), request.TaskID).Scan(&workspaceID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && workspaceID != request.WorkspaceID {
		return repoerrors.ErrTaskNotFound
	}
	return err
}

func (r *Repository) workflowCompletionRequestReplayTx(
	ctx context.Context,
	tx *sqlx.Tx,
	request models.WorkflowCompletionRequest,
) (*models.WorkflowCompletionRequestResult, bool, error) {
	var recordedWorkspace, recordedDigest string
	err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT workspace_id, payload_digest FROM task_workflow_completion_operations
		WHERE task_id = ? AND operation_id = ?
	`), request.TaskID, request.OperationID).Scan(&recordedWorkspace, &recordedDigest)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if recordedWorkspace != request.WorkspaceID || recordedDigest != request.PayloadDigest {
		return nil, true, repoerrors.ErrTaskOperationConflict
	}
	current, err := r.workflowCompletionEvaluationTx(ctx, tx, request.TaskID)
	if err != nil {
		return nil, true, err
	}
	return &models.WorkflowCompletionRequestResult{Evaluation: current, AlreadyApplied: true}, true, nil
}

func (r *Repository) workflowCompletionEvaluationTx(
	ctx context.Context,
	tx *sqlx.Tx,
	taskID string,
) (*models.WorkflowCompletionEvaluation, error) {
	return scanWorkflowCompletionEvaluation(tx.QueryRowxContext(ctx, tx.Rebind(`
		SELECT task_id, workspace_id, workflow_id, step_id, version, state, reason, expected, observed,
		       action, safe_url, entry_id, owner_epoch, owner_session_id, owner_turn_id, cause, selected_candidate_id, candidate_id,
		       candidate_updated_at, candidate_head_sha, candidate_base_sha, candidate_generation,
	       policy_updated_at, policy_generation, correction_sequence, proof_id, transition_id,
	       evaluations, started_at, retry_at, deadline, updated_at
		FROM task_workflow_completions WHERE task_id = ?
	`), taskID))
}

func (r *Repository) workflowCompletionRequestEvaluationTx(
	ctx context.Context,
	tx *sqlx.Tx,
	request models.WorkflowCompletionRequest,
) (*models.WorkflowCompletionEvaluation, error) {
	current, err := r.workflowCompletionEvaluationTx(ctx, tx, request.TaskID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (current.WorkspaceID != request.WorkspaceID || current.Version != request.ExpectedVersion) {
		return nil, repoerrors.ErrWorkflowCompletionVersionConflict
	}
	if err != nil {
		return nil, err
	}
	if workflowCompletionRequestIsUnavailable(current, request, r.nowUTC()) {
		return nil, repoerrors.ErrWorkflowCompletionVersionConflict
	}
	if matches, err := r.workflowCompletionVisitMatchesTx(ctx, tx, current); err != nil {
		return nil, err
	} else if !matches {
		return nil, repoerrors.ErrWorkflowCompletionVersionConflict
	}
	return current, nil
}

func (r *Repository) workflowCompletionVisitMatchesTx(
	ctx context.Context,
	tx *sqlx.Tx,
	value *models.WorkflowCompletionEvaluation,
) (bool, error) {
	var workflowID, stepID string
	if err := tx.QueryRowxContext(ctx, tx.Rebind(`
		SELECT COALESCE(workflow_id, ''), COALESCE(workflow_step_id, '') FROM tasks WHERE id = ?
	`), value.TaskID).Scan(&workflowID, &stepID); err != nil {
		return false, err
	}
	entryID, err := r.getLatestTaskStepTransitionIDTx(ctx, tx, value.TaskID)
	if err != nil {
		return false, err
	}
	return value.WorkflowID == workflowID && value.StepID == stepID && value.EntryID == entryID, nil
}

func workflowCompletionRequestIsUnavailable(
	current *models.WorkflowCompletionEvaluation,
	request models.WorkflowCompletionRequest,
	now time.Time,
) bool {
	checkingActive := current.State == models.WorkflowCompletionStateChecking &&
		!models.WorkflowCompletionLeaseExpired(current, now)
	return current.State == models.WorkflowCompletionStateComplete || checkingActive ||
		current.State == models.WorkflowCompletionStateReserved ||
		request.SelectedCandidateID != "" && current.Action != "select_change_request"
}

func (r *Repository) reserveWorkflowCompletionRequestTx(
	ctx context.Context,
	tx *sqlx.Tx,
	request models.WorkflowCompletionRequest,
	current *models.WorkflowCompletionEvaluation,
) (*models.WorkflowCompletionRequestResult, error) {
	now := r.nowUTC()
	if err := resetWorkflowCompletionRetryBudget(current, now); err != nil {
		return nil, err
	}
	if err := r.selectWorkflowCompletionCandidateTx(ctx, tx, request, current); err != nil {
		return nil, err
	}
	current.CandidateID = ""
	current.CandidateUpdatedAt = time.Time{}
	current.CandidateHeadSHA = ""
	current.CandidateBaseSHA = ""
	current.CandidateGeneration++
	current.ProofID = ""
	current.Deadline = time.Time{}
	current.State = models.WorkflowCompletionStateReserved
	current.Reason = ""
	current.Expected = "fresh authorized provider evidence"
	current.Observed = "workflow completion retry queued"
	current.Action = "retry"
	current.RetryAt = now
	current.Version++
	current.UpdatedAt = now
	if err := r.saveWorkflowCompletionRequestTx(ctx, tx, request, current, now); err != nil {
		return nil, err
	}
	return &models.WorkflowCompletionRequestResult{Evaluation: current}, nil
}

func resetWorkflowCompletionRetryBudget(current *models.WorkflowCompletionEvaluation, now time.Time) error {
	if current.State == models.WorkflowCompletionStateExhausted &&
		(current.StartedAt.IsZero() || now.Before(current.StartedAt.Add(workflowCompletionEvaluationWindow))) {
		return ErrWorkflowCompletionRateLimited
	}
	current.StartedAt = time.Time{}
	current.Evaluations = 0
	return nil
}

func (r *Repository) selectWorkflowCompletionCandidateTx(
	ctx context.Context,
	tx *sqlx.Tx,
	request models.WorkflowCompletionRequest,
	current *models.WorkflowCompletionEvaluation,
) error {
	if request.SelectedCandidateID == "" {
		return nil
	}
	var state string
	var detachedAt sql.NullTime
	err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT state, detached_at FROM github_task_prs
		WHERE id = ? AND task_id = ? AND workspace_id = ?
	`), request.SelectedCandidateID, request.TaskID, request.WorkspaceID).Scan(&state, &detachedAt)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (detachedAt.Valid || !strings.EqualFold(state, "open")) {
		return repoerrors.ErrWorkflowCompletionLinkNotFound
	}
	if err != nil {
		return err
	}
	current.SelectedCandidateID = request.SelectedCandidateID
	current.SafeURL = selectedWorkflowCompletionURL(ctx, tx, r.db.Rebind, request)
	return nil
}

func (r *Repository) saveWorkflowCompletionRequestTx(
	ctx context.Context,
	tx *sqlx.Tx,
	request models.WorkflowCompletionRequest,
	current *models.WorkflowCompletionEvaluation,
	now time.Time,
) error {
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_workflow_completions
		SET version = ?, state = ?, reason = ?, expected = ?, observed = ?, action = ?, safe_url = ?,
		    selected_candidate_id = ?, candidate_id = '', candidate_updated_at = NULL,
		    candidate_head_sha = '', candidate_base_sha = '', candidate_generation = ?,
		    proof_id = '', evaluations = ?, started_at = ?, retry_at = ?, deadline = ?, updated_at = ?
		WHERE task_id = ? AND version = ?
	`), current.Version, current.State, current.Reason, current.Expected, current.Observed, current.Action, current.SafeURL,
		current.SelectedCandidateID, current.CandidateGeneration, current.Evaluations, workflowCompletionTime(current.StartedAt),
		workflowCompletionTime(current.RetryAt), workflowCompletionTime(current.Deadline), current.UpdatedAt,
		request.TaskID, request.ExpectedVersion); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_workflow_completion_operations
			(workspace_id, task_id, operation_id, payload_digest, result_version, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`), request.WorkspaceID, request.TaskID, request.OperationID, request.PayloadDigest, current.Version, now); err != nil {
		return err
	}
	return tx.Commit()
}

func selectedWorkflowCompletionURL(
	ctx context.Context,
	tx *sqlx.Tx,
	rebind func(string) string,
	request models.WorkflowCompletionRequest,
) string {
	var raw string
	if err := tx.QueryRowContext(ctx, rebind(`SELECT pr_url FROM github_task_prs WHERE id = ? AND task_id = ? AND workspace_id = ?`),
		request.SelectedCandidateID, request.TaskID, request.WorkspaceID).Scan(&raw); err != nil {
		return ""
	}
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed == nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Host == "" || parsed.User != nil || parsed.Opaque != "" {
		return ""
	}
	parsed.RawQuery = ""
	parsed.ForceQuery = false
	parsed.Fragment = ""
	parsed.RawFragment = ""
	return parsed.String()
}

// SaveWorkflowCompletionEvaluation compares the row version and persists one
// state transition. A checking state consumes one bounded provider evaluation.
func (r *Repository) SaveWorkflowCompletionEvaluation(
	ctx context.Context,
	value *models.WorkflowCompletionEvaluation,
	expectedVersion int64,
) (*models.WorkflowCompletionEvaluation, bool, error) {
	if !workflowCompletionEvaluationIdentityValid(value) {
		return nil, false, errors.New("workflow completion evaluation identity is incomplete")
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, value.TaskID); err != nil {
		return nil, false, err
	}
	current, err := r.workflowCompletionEvaluationTx(ctx, tx, value.TaskID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, false, err
	}
	found := err == nil
	if !workflowCompletionEvaluationVersionMatches(current, found, expectedVersion) {
		return nil, false, nil
	}
	now := r.nowUTC()
	if found {
		if current.WorkspaceID != value.WorkspaceID || current.CorrectionSequence != value.CorrectionSequence {
			return nil, false, nil
		}
		if err := prepareExistingWorkflowCompletionEvaluation(current, value, now); err != nil {
			return nil, false, err
		}
	} else {
		prepareNewWorkflowCompletionEvaluation(value, now)
	}
	if value.State == models.WorkflowCompletionStateChecking || value.State == models.WorkflowCompletionStateReady {
		value.Deadline = now.Add(models.WorkflowCompletionLeaseDuration)
	} else {
		value.Deadline = time.Time{}
	}
	value.Version = expectedVersion + 1
	value.UpdatedAt = now
	if err := r.saveWorkflowCompletionEvaluationTx(ctx, tx, value); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	copy := *value
	return &copy, true, nil
}

func workflowCompletionEvaluationIdentityValid(value *models.WorkflowCompletionEvaluation) bool {
	return value != nil && strings.TrimSpace(value.TaskID) != "" && strings.TrimSpace(value.WorkspaceID) != "" &&
		strings.TrimSpace(value.WorkflowID) != "" && strings.TrimSpace(value.StepID) != "" && value.State != ""
}

func workflowCompletionEvaluationVersionMatches(
	current *models.WorkflowCompletionEvaluation,
	found bool,
	expectedVersion int64,
) bool {
	return found && current.Version == expectedVersion || !found && expectedVersion == 0
}

func prepareExistingWorkflowCompletionEvaluation(
	current, value *models.WorkflowCompletionEvaluation,
	now time.Time,
) error {
	if value.State == models.WorkflowCompletionStateChecking {
		if err := prepareWorkflowCompletionEvaluationBudget(current, value, now); err != nil {
			return err
		}
	} else {
		value.StartedAt = current.StartedAt
		value.Evaluations = current.Evaluations
	}
	value.CandidateGeneration = current.CandidateGeneration
	if completionCandidateChanged(current, value) {
		value.CandidateGeneration++
	}
	value.PolicyGeneration = current.PolicyGeneration
	if current.PolicyGeneration == 0 || !current.PolicyUpdatedAt.Equal(value.PolicyUpdatedAt) {
		value.PolicyGeneration++
	}
	return nil
}

func prepareWorkflowCompletionEvaluationBudget(
	current, value *models.WorkflowCompletionEvaluation,
	now time.Time,
) error {
	if !workflowCompletionIntentMatches(current, value) || current.StartedAt.IsZero() {
		value.StartedAt = now
		value.Evaluations = 1
		return nil
	}
	if now.Sub(current.StartedAt) >= workflowCompletionEvaluationWindow ||
		current.Evaluations >= workflowCompletionEvaluationLimit {
		return ErrWorkflowCompletionRateLimited
	}
	value.StartedAt = current.StartedAt
	value.Evaluations = current.Evaluations + 1
	return nil
}

func workflowCompletionIntentMatches(
	current, value *models.WorkflowCompletionEvaluation,
) bool {
	return current.WorkflowID == value.WorkflowID && current.StepID == value.StepID &&
		current.EntryID == value.EntryID && current.OwnerEpoch == value.OwnerEpoch &&
		current.OwnerSessionID == value.OwnerSessionID && current.SelectedCandidateID == value.SelectedCandidateID &&
		current.OwnerTurnID == value.OwnerTurnID && current.Cause == value.Cause &&
		current.PolicyUpdatedAt.Equal(value.PolicyUpdatedAt)
}

func prepareNewWorkflowCompletionEvaluation(value *models.WorkflowCompletionEvaluation, now time.Time) {
	if value.State == models.WorkflowCompletionStateChecking {
		value.StartedAt = now
		value.Evaluations = 1
	}
	if value.CandidateID != "" {
		value.CandidateGeneration = 1
	}
	value.PolicyGeneration = 1
}

func (r *Repository) saveWorkflowCompletionEvaluationTx(
	ctx context.Context,
	tx *sqlx.Tx,
	value *models.WorkflowCompletionEvaluation,
) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO task_workflow_completions (
			task_id, workspace_id, workflow_id, step_id, version, state, reason, expected, observed,
			action, safe_url, entry_id, owner_epoch, owner_session_id, owner_turn_id, cause, selected_candidate_id, candidate_id,
			candidate_updated_at, candidate_head_sha, candidate_base_sha, candidate_generation,
			policy_updated_at, policy_generation, correction_sequence, proof_id, transition_id,
			evaluations, started_at, retry_at, deadline, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(task_id) DO UPDATE SET
			workspace_id=excluded.workspace_id, workflow_id=excluded.workflow_id, step_id=excluded.step_id,
			version=excluded.version, state=excluded.state, reason=excluded.reason, expected=excluded.expected,
			observed=excluded.observed, action=excluded.action, safe_url=excluded.safe_url,
			entry_id=excluded.entry_id, owner_epoch=excluded.owner_epoch, owner_session_id=excluded.owner_session_id,
			owner_turn_id=excluded.owner_turn_id, cause=excluded.cause,
			selected_candidate_id=excluded.selected_candidate_id,
			candidate_id=excluded.candidate_id, candidate_updated_at=excluded.candidate_updated_at,
			candidate_head_sha=excluded.candidate_head_sha, candidate_base_sha=excluded.candidate_base_sha,
			candidate_generation=excluded.candidate_generation, policy_updated_at=excluded.policy_updated_at,
			policy_generation=excluded.policy_generation, correction_sequence=excluded.correction_sequence,
			proof_id=excluded.proof_id, transition_id=excluded.transition_id, evaluations=excluded.evaluations,
			started_at=excluded.started_at, retry_at=excluded.retry_at, deadline=excluded.deadline,
			updated_at=excluded.updated_at
	`), value.TaskID, value.WorkspaceID, value.WorkflowID, value.StepID, value.Version, value.State,
		value.Reason, value.Expected, value.Observed, value.Action, value.SafeURL, value.EntryID,
		value.OwnerEpoch, value.OwnerSessionID, value.OwnerTurnID, value.Cause, value.SelectedCandidateID, value.CandidateID, workflowCompletionTime(value.CandidateUpdatedAt),
		value.CandidateHeadSHA, value.CandidateBaseSHA, value.CandidateGeneration,
		workflowCompletionTime(value.PolicyUpdatedAt), value.PolicyGeneration, value.CorrectionSequence,
		value.ProofID, value.TransitionID, value.Evaluations, workflowCompletionTime(value.StartedAt),
		workflowCompletionTime(value.RetryAt), workflowCompletionTime(value.Deadline), value.UpdatedAt)
	return err
}

func completionCandidateChanged(current, next *models.WorkflowCompletionEvaluation) bool {
	return current.SelectedCandidateID != next.SelectedCandidateID || current.CandidateID != next.CandidateID || !current.CandidateUpdatedAt.Equal(next.CandidateUpdatedAt) ||
		current.CandidateHeadSHA != next.CandidateHeadSHA || current.CandidateBaseSHA != next.CandidateBaseSHA
}

func workflowCompletionTime(value time.Time) interface{} {
	if value.IsZero() {
		return nil
	}
	return value.UTC()
}

func (r *Repository) workflowCompletionProofMatchesTx(
	ctx context.Context,
	tx *sql.Tx,
	taskID, workflowID, sourceStepID string,
) (bool, error) {
	proof, hasProof := models.WorkflowCompletionProofFromContext(ctx, taskID, sourceStepID)
	policyRequired, err := r.workflowCompletionPolicyRequiredTx(ctx, tx, workflowID, sourceStepID)
	if err != nil {
		return false, err
	}
	if !hasProof {
		return !policyRequired, nil
	}
	if !policyRequired || !workflowCompletionProofIdentityMatches(proof, taskID, workflowID, sourceStepID) {
		return false, nil
	}
	state, err := readWorkflowCompletionProofStateTx(ctx, tx, r.db.Rebind, proof.WorkspaceID, taskID)
	if err != nil {
		return false, err
	}
	if state == nil || !workflowCompletionStoredProofMatches(state, proof, workflowID, sourceStepID, models.WorkflowCompletionCauseFromContext(ctx, taskID)) {
		return false, nil
	}
	if matches, err := r.workflowCompletionProofEntryMatchesTx(ctx, tx, taskID, proof.EntryID); err != nil || !matches {
		return false, err
	}
	if matches, err := r.workflowCompletionProofPolicyMatchesTx(ctx, tx, workflowID, sourceStepID, proof.PolicyUpdatedAt); err != nil || !matches {
		return false, err
	}
	if matches, err := r.workflowCompletionCandidateMatchesTx(ctx, tx, taskID, proof); err != nil || !matches {
		return false, err
	}
	return r.workflowCompletionProofOwnerMatchesTx(ctx, tx, taskID, sourceStepID, proof)
}

type workflowCompletionProofState struct {
	version            int64
	state              string
	proofID            string
	workflowID         string
	stepID             string
	entryID            int64
	ownerEpoch         int64
	ownerSessionID     string
	ownerTurnID        string
	cause              string
	selectedCandidate  string
	policyUpdatedAt    sql.NullTime
	candidateID        string
	candidateUpdatedAt sql.NullTime
	candidateHeadSHA   string
	correctionSequence int64
}

func readWorkflowCompletionProofStateTx(
	ctx context.Context,
	tx *sql.Tx,
	rebind func(string) string,
	workspaceID, taskID string,
) (*workflowCompletionProofState, error) {
	state := &workflowCompletionProofState{}
	err := tx.QueryRowContext(ctx, rebind(`
		SELECT version, state, proof_id, workflow_id, step_id, entry_id, owner_epoch, owner_session_id,
		       owner_turn_id, cause, selected_candidate_id, policy_updated_at, candidate_id,
	       candidate_updated_at, candidate_head_sha, correction_sequence
		FROM task_workflow_completions WHERE task_id = ? AND workspace_id = ?`), taskID, workspaceID).Scan(
		&state.version, &state.state, &state.proofID, &state.workflowID, &state.stepID,
		&state.entryID, &state.ownerEpoch, &state.ownerSessionID, &state.ownerTurnID, &state.cause,
		&state.selectedCandidate, &state.policyUpdatedAt, &state.candidateID, &state.candidateUpdatedAt,
		&state.candidateHeadSHA, &state.correctionSequence)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return state, nil
}

func workflowCompletionProofIdentityMatches(
	proof models.WorkflowCompletionProof,
	taskID, workflowID, sourceStepID string,
) bool {
	return proof.TaskID == taskID && proof.WorkflowID == workflowID && proof.SourceStepID == sourceStepID &&
		proof.ProofID != "" && proof.CandidateID != "" && proof.CandidateHeadSHA != "" && proof.CandidateBaseSHA != ""
}

func workflowCompletionStoredProofMatches(
	state *workflowCompletionProofState,
	proof models.WorkflowCompletionProof,
	workflowID, sourceStepID, cause string,
) bool {
	return workflowCompletionStoredProofVersionMatches(state, proof) &&
		workflowCompletionStoredProofVisitMatches(state, proof, workflowID, sourceStepID) &&
		workflowCompletionStoredProofOwnerMatches(state, proof, cause) &&
		workflowCompletionStoredProofCandidateMatches(state, proof) &&
		workflowCompletionStoredProofPolicyMatches(state, proof) &&
		state.correctionSequence == proof.CorrectionSequence
}

func workflowCompletionStoredProofVersionMatches(
	state *workflowCompletionProofState,
	proof models.WorkflowCompletionProof,
) bool {
	return state.version == proof.StateVersion && state.state == models.WorkflowCompletionStateReady && state.proofID == proof.ProofID
}

func workflowCompletionStoredProofVisitMatches(
	state *workflowCompletionProofState,
	proof models.WorkflowCompletionProof,
	workflowID, sourceStepID string,
) bool {
	return state.workflowID == workflowID && state.stepID == sourceStepID && state.entryID == proof.EntryID
}

func workflowCompletionStoredProofOwnerMatches(
	state *workflowCompletionProofState,
	proof models.WorkflowCompletionProof,
	cause string,
) bool {
	return state.ownerTurnID == proof.OwnerTurnID && state.cause == cause
}

func workflowCompletionStoredProofCandidateMatches(
	state *workflowCompletionProofState,
	proof models.WorkflowCompletionProof,
) bool {
	selectedMatches := state.selectedCandidate == "" || state.selectedCandidate == proof.CandidateID
	revisionMatches := state.candidateUpdatedAt.Valid && state.candidateUpdatedAt.Time.Equal(proof.CandidateUpdatedAt) &&
		state.candidateHeadSHA == proof.CandidateHeadSHA
	return selectedMatches && state.candidateID == proof.CandidateID && revisionMatches
}

func workflowCompletionStoredProofPolicyMatches(
	state *workflowCompletionProofState,
	proof models.WorkflowCompletionProof,
) bool {
	return state.policyUpdatedAt.Valid && state.policyUpdatedAt.Time.Equal(proof.PolicyUpdatedAt)
}

func (r *Repository) workflowCompletionProofEntryMatchesTx(
	ctx context.Context,
	tx *sql.Tx,
	taskID string,
	expectedEntryID int64,
) (bool, error) {
	latestEntryID, err := r.getLatestTaskStepTransitionIDTx(ctx, tx, taskID)
	return latestEntryID == expectedEntryID, err
}

func (r *Repository) workflowCompletionProofPolicyMatchesTx(
	ctx context.Context,
	tx *sql.Tx,
	workflowID, stepID string,
	expectedUpdatedAt time.Time,
) (bool, error) {
	var current sql.NullTime
	err := tx.QueryRowContext(ctx, r.db.Rebind(
		`SELECT updated_at FROM workflow_steps WHERE id = ? AND workflow_id = ?`,
	), stepID, workflowID).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return current.Valid && current.Time.Equal(expectedUpdatedAt), nil
}

func (r *Repository) workflowCompletionCandidateMatchesTx(
	ctx context.Context,
	tx *sql.Tx,
	taskID string,
	proof models.WorkflowCompletionProof,
) (bool, error) {
	var workspaceID, candidateTaskID, currentHead, candidateState, inboxEvidence string
	var currentUpdatedAt, detachedAt sql.NullTime
	err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT workspace_id, task_id, updated_at, head_sha, state, detached_at, COALESCE(inbox_evidence, '')
		FROM github_task_prs WHERE id = ?`), proof.CandidateID).Scan(
		&workspaceID, &candidateTaskID, &currentUpdatedAt, &currentHead, &candidateState, &detachedAt, &inboxEvidence)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var persistedCandidate struct {
		BaseSHA string `json:"base_sha"`
	}
	if json.Unmarshal([]byte(inboxEvidence), &persistedCandidate) != nil || persistedCandidate.BaseSHA == "" {
		return false, nil
	}
	return workflowCompletionCandidateMatches(workspaceID, candidateTaskID, taskID, currentUpdatedAt,
		currentHead, candidateState, detachedAt, persistedCandidate.BaseSHA, proof), nil
}

func workflowCompletionCandidateMatches(
	workspaceID, candidateTaskID, taskID string,
	updatedAt sql.NullTime,
	headSHA, state string,
	detachedAt sql.NullTime,
	baseSHA string,
	proof models.WorkflowCompletionProof,
) bool {
	identityMatches := workspaceID == proof.WorkspaceID && candidateTaskID == taskID && !detachedAt.Valid
	revisionMatches := updatedAt.Valid && updatedAt.Time.Equal(proof.CandidateUpdatedAt) &&
		headSHA == proof.CandidateHeadSHA && baseSHA == proof.CandidateBaseSHA
	return identityMatches && revisionMatches && strings.EqualFold(state, "open")
}

func (r *Repository) workflowCompletionProofOwnerMatchesTx(
	ctx context.Context,
	tx *sql.Tx,
	taskID, sourceStepID string,
	proof models.WorkflowCompletionProof,
) (bool, error) {
	if proof.OwnerEpoch <= 0 {
		return true, nil
	}
	owner, guarded := models.WorkflowSessionOwnerGuardFromContext(ctx, taskID, sourceStepID)
	if !guarded || int64(owner.OwnerEpoch) != proof.OwnerEpoch || owner.EntryID != proof.EntryID ||
		owner.SessionID != proof.OwnerSessionID || owner.TurnID != proof.OwnerTurnID {
		return false, nil
	}
	return r.workflowSessionOwnerGuardMatchesTx(ctx, tx, taskID, sourceStepID)
}

func (r *Repository) workflowCompletionPolicyRequiredTx(
	ctx context.Context,
	tx *sql.Tx,
	workflowID, stepID string,
) (bool, error) {
	var raw sql.NullString
	err := tx.QueryRowContext(ctx, r.db.Rebind(`
		SELECT completion_conditions FROM workflow_steps WHERE id = ? AND workflow_id = ?
	`), stepID, workflowID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	value := strings.TrimSpace(raw.String)
	return value != "" && value != "null", nil
}

func (r *Repository) recordWorkflowCompletionProofTx(
	ctx context.Context,
	tx *sql.Tx,
	taskID, sourceStepID string,
	transitionID int64,
) error {
	proof, hasProof := models.WorkflowCompletionProofFromContext(ctx, taskID, sourceStepID)
	if !hasProof {
		return nil
	}
	result, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_workflow_completions
		SET state = ?, proof_id = '', transition_id = ?, version = version + 1, updated_at = ?
		WHERE task_id = ? AND version = ? AND proof_id = ? AND correction_sequence = ?
	`), models.WorkflowCompletionStateComplete, transitionID, r.nowUTC(), taskID,
		proof.StateVersion, proof.ProofID, proof.CorrectionSequence)
	if err != nil {
		return err
	}
	if affected, err := result.RowsAffected(); err != nil {
		return err
	} else if affected != 1 {
		return ErrWorkflowCompletionVersionConflict
	}
	return nil
}

// MarkWorkflowCompletionCorrection retires any pending automatic-exit proof so
// a cancellation or material correction requires a fresh owner decision.
func (r *Repository) MarkWorkflowCompletionCorrection(ctx context.Context, taskID string) error {
	if strings.TrimSpace(taskID) == "" {
		return nil
	}
	tx, err := r.db.BeginTxx(ctx, r.hierarchyTxOptions())
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockTaskRowInTx(ctx, tx, taskID); err != nil {
		return err
	}
	if err := r.markWorkflowCompletionCorrectionTx(ctx, tx, taskID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) markWorkflowCompletionCorrectionTx(ctx context.Context, tx interface {
	ExecContext(context.Context, string, ...interface{}) (sql.Result, error)
}, taskID string) error {
	if strings.TrimSpace(taskID) == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, r.db.Rebind(`
		UPDATE task_workflow_completions
		SET version = version + 1, correction_sequence = correction_sequence + 1,
			state = ?, reason = 'new_input', expected = 'current owner decision',
			observed = 'new user input arrived', action = 'review_input', proof_id = '',
			started_at = NULL, evaluations = 0, retry_at = NULL,
			updated_at = ?
		WHERE task_id = ? AND state IN (?, ?, ?, ?)
	`), models.WorkflowCompletionStateBlocked, r.nowUTC(), taskID,
		models.WorkflowCompletionStateChecking, models.WorkflowCompletionStateReady,
		models.WorkflowCompletionStateBlocked, models.WorkflowCompletionStateReserved)
	return err
}
