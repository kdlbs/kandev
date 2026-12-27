package sqlite

import (
	"context"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
)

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
	if strings.TrimSpace(taskID) == "" {
		return nil, nil
	}
	rows, err := r.ro.QueryContext(ctx, r.db.Rebind(`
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
