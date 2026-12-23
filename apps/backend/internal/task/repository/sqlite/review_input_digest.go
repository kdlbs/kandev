package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
)

type workflowReviewQueryer interface {
	ExecContext(context.Context, string, ...interface{}) (sql.Result, error)
	QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...interface{}) *sql.Row
}

func workflowReviewMissingSchema(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "no such table") ||
		strings.Contains(message, "no such column") ||
		strings.Contains(message, "does not exist")
}

// ListWorkflowReviewPRInputs reads the persisted semantic candidate inputs for
// review renewal. Evidence-only columns are intentionally omitted so provider
// polling cannot churn an approved review.
func (r *Repository) ListWorkflowReviewPRInputs(
	ctx context.Context,
	taskID string,
) ([]models.WorkflowReviewPRInput, error) {
	return workflowReviewPRInputs(ctx, r.ro, r.db.Rebind, taskID)
}

func workflowReviewPRInputs(
	ctx context.Context,
	queryer workflowReviewQueryer,
	rebind func(string) string,
	taskID string,
) ([]models.WorkflowReviewPRInput, error) {
	if strings.TrimSpace(taskID) == "" {
		return nil, nil
	}
	rows, err := queryer.QueryContext(ctx, rebind(`
		SELECT id, COALESCE(state, ''), COALESCE(head_sha, ''), COALESCE(inbox_evidence, '')
		FROM github_task_prs
		WHERE task_id = ? AND detached_at IS NULL
		ORDER BY id
	`), taskID)
	if workflowReviewMissingSchema(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	inputs := make([]models.WorkflowReviewPRInput, 0)
	for rows.Next() {
		var candidateID, state, headSHA, inboxEvidence string
		if err := rows.Scan(&candidateID, &state, &headSHA, &inboxEvidence); err != nil {
			return nil, err
		}
		inputs = append(inputs, models.WorkflowReviewPRInput{
			CandidateID: candidateID, State: state, HeadSHA: headSHA,
			BaseSHA: models.WorkflowReviewPRBaseSHA(inboxEvidence),
		})
	}
	return inputs, rows.Err()
}

func workflowReviewLocalInputs(
	ctx context.Context,
	queryer workflowReviewQueryer,
	rebind func(string) string,
	taskID string,
) ([]models.WorkflowReviewLocalInput, error) {
	if strings.TrimSpace(taskID) == "" {
		return nil, nil
	}
	rows, err := queryer.QueryContext(ctx, rebind(`
		SELECT session_id, COALESCE(content_digest, '')
		FROM task_session_git_snapshots
		WHERE session_id IN (SELECT id FROM task_sessions WHERE task_id = ?)
		ORDER BY `+snapshotRankExpr+`, created_at DESC, id DESC
	`), taskID)
	if workflowReviewMissingSchema(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	seen := make(map[string]struct{})
	inputs := make([]models.WorkflowReviewLocalInput, 0)
	for rows.Next() {
		var sessionID, digest string
		if err := rows.Scan(&sessionID, &digest); err != nil {
			return nil, err
		}
		digest = strings.TrimSpace(digest)
		if sessionID == "" || digest == "" {
			continue
		}
		if _, duplicate := seen[sessionID]; duplicate {
			continue
		}
		seen[sessionID] = struct{}{}
		inputs = append(inputs, models.WorkflowReviewLocalInput{SessionID: sessionID, Digest: digest})
	}
	return inputs, rows.Err()
}

func workflowReviewFallbackCandidate(
	ctx context.Context,
	queryer workflowReviewQueryer,
	rebind func(string) string,
	workspaceID, taskID string,
) (candidateID, headSHA, baseSHA string, err error) {
	if strings.TrimSpace(taskID) == "" {
		return "", "", "", nil
	}
	query := `SELECT COALESCE(candidate_id, ''), COALESCE(candidate_head_sha, ''), COALESCE(candidate_base_sha, '')
		FROM task_workflow_completions WHERE task_id = ?`
	args := []interface{}{taskID}
	if workspaceID != "" {
		query += ` AND workspace_id = ?`
		args = append(args, workspaceID)
	}
	err = queryer.QueryRowContext(ctx, rebind(query), args...).Scan(&candidateID, &headSHA, &baseSHA)
	if errors.Is(err, sql.ErrNoRows) || workflowReviewMissingSchema(err) {
		return "", "", "", nil
	}
	return candidateID, headSHA, baseSHA, err
}

func workflowReviewInputSnapshotTx(
	ctx context.Context,
	tx workflowReviewQueryer,
	rebind func(string) string,
	taskID, workflowID, stepID string,
	entryID int64,
) (models.WorkflowReviewInputSnapshot, error) {
	snapshot := models.WorkflowReviewInputSnapshot{
		TaskID: taskID, WorkflowID: workflowID, StepID: stepID, EntryID: entryID,
	}
	prs, err := workflowReviewPRInputs(ctx, tx, rebind, taskID)
	if err != nil {
		return snapshot, err
	}
	locals, err := workflowReviewLocalInputs(ctx, tx, rebind, taskID)
	if err != nil {
		return snapshot, err
	}
	snapshot.PRs = prs
	snapshot.Locals = locals
	if len(prs) == 0 && len(locals) == 0 {
		var workspaceID string
		_ = tx.QueryRowContext(ctx, rebind(`SELECT COALESCE(workspace_id, '') FROM tasks WHERE id = ?`), taskID).Scan(&workspaceID)
		candidateID, headSHA, baseSHA, fallbackErr := workflowReviewFallbackCandidate(ctx, tx, rebind, workspaceID, taskID)
		if fallbackErr != nil {
			return snapshot, fallbackErr
		}
		snapshot.CandidateID = candidateID
		snapshot.HeadSHA = headSHA
		snapshot.BaseSHA = baseSHA
	}
	return snapshot, nil
}

func (r *Repository) workflowReviewMoveGuardMatchesTx(
	ctx context.Context,
	tx workflowReviewQueryer,
	taskID, workflowID, sourceStepID string,
) (bool, error) {
	candidate, hasCandidate, err := workflowLatestReviewCandidateTx(ctx, tx, r.db.Rebind, taskID)
	if err != nil {
		return false, err
	}
	if !hasCandidate || candidate.DestinationStepID != sourceStepID {
		return true, nil
	}
	if candidate.ReviewState == models.WorkflowReviewStateSkipped {
		return true, nil
	}
	if candidate.ReviewState != models.WorkflowReviewStateApproved ||
		candidate.Disposition != models.WorkflowReviewDispositionPass {
		return false, nil
	}
	var openCount int
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT COUNT(*) FROM workflow_review_findings
		WHERE task_id = ? AND lineage_id = ? AND status = ?`),
		taskID, candidate.LineageID, models.WorkflowReviewFindingStateOpen).Scan(&openCount); err != nil {
		if workflowReviewMissingSchema(err) {
			return false, nil
		}
		return false, err
	}
	if openCount > 0 {
		return false, nil
	}
	entryID, err := r.getLatestTaskStepTransitionIDTx(ctx, tx, taskID)
	if err != nil {
		return false, err
	}
	matches, err := r.workflowReviewGenerationGuardMatchesTx(ctx, tx, taskID, sourceStepID, candidate)
	if err != nil || !matches {
		return false, err
	}
	snapshot, err := workflowReviewInputSnapshotTx(ctx, tx, r.db.Rebind, taskID, workflowID, sourceStepID, entryID)
	if err != nil {
		return false, err
	}
	return models.WorkflowReviewInputDigest(snapshot) == candidate.InputDigest, nil
}

func (r *Repository) workflowReviewGenerationGuardMatchesTx(
	ctx context.Context,
	tx workflowReviewQueryer,
	taskID, sourceStepID string,
	candidate workflowReviewCandidateGuardRecord,
) (bool, error) {
	generation, err := workflowReviewInputGenerationQuery(
		ctx, tx, r.db.Rebind, r.db.DriverName(), taskID, true,
	)
	if err != nil {
		return false, err
	}
	if guardGeneration, _, hasGuard := models.WorkflowReviewMoveGuardFromContext(ctx, taskID, sourceStepID); hasGuard &&
		guardGeneration != generation {
		return false, nil
	}
	return candidate.InputGeneration == generation, nil
}

type workflowReviewCandidateGuardRecord struct {
	DestinationStepID string
	LineageID         string
	ReviewState       string
	Disposition       string
	InputDigest       string
	InputGeneration   int64
}

func workflowLatestReviewCandidateTx(
	ctx context.Context,
	tx workflowReviewQueryer,
	rebind func(string) string,
	taskID string,
) (workflowReviewCandidateGuardRecord, bool, error) {
	var record workflowReviewCandidateGuardRecord
	err := tx.QueryRowContext(ctx, rebind(`
		SELECT COALESCE(destination_step_id, ''), COALESCE(lineage_id, ''),
		       COALESCE(review_state, ''), COALESCE(disposition, ''), COALESCE(input_digest, ''),
		       COALESCE(input_generation, 0)
		FROM workflow_review_candidates
		WHERE task_id = ?
		ORDER BY generation DESC, updated_at DESC, created_at DESC
		LIMIT 1
	`), taskID).Scan(&record.DestinationStepID, &record.LineageID,
		&record.ReviewState, &record.Disposition, &record.InputDigest, &record.InputGeneration)
	if errors.Is(err, sql.ErrNoRows) || workflowReviewMissingSchema(err) {
		return workflowReviewCandidateGuardRecord{}, false, nil
	}
	if err != nil {
		return record, false, err
	}
	return record, true, nil
}
