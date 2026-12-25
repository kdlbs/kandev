package handlers

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type failingWorkflowReviewRepo struct {
	*sqliterepo.Repository
	failLookup bool
	failOpen   bool
}

func (r *failingWorkflowReviewRepo) GetLatestWorkflowReviewCandidate(
	ctx context.Context,
	taskID string,
) (*models.WorkflowReviewCandidate, error) {
	if r.failLookup {
		return nil, errors.New("review candidate lookup unavailable")
	}
	return r.Repository.GetLatestWorkflowReviewCandidate(ctx, taskID)
}

func (r *failingWorkflowReviewRepo) ListOpenWorkflowReviewFindings(
	ctx context.Context,
	taskID, lineageID string,
) ([]*models.WorkflowReviewFinding, error) {
	if r.failOpen {
		return nil, errors.New("review findings lookup unavailable")
	}
	return r.Repository.ListOpenWorkflowReviewFindings(ctx, taskID, lineageID)
}

func TestWorkflowCompletionReviewFailsClosedOnReadErrors(t *testing.T) {
	ctx := context.Background()
	svc, repo := newTestTaskService(t)
	_, target, session := seedTaskWithSession(t, svc, repo, models.TaskSessionStateWaitingForInput)
	target.WorkflowStepID = "step-review"
	require.NoError(t, repo.UpdateTask(ctx, target))
	candidate := seedWorkflowReviewCandidateForHandler(t, repo, target, session.ID)
	_ = candidate
	msg := makeWSMessage(t, ws.ActionMCPStepComplete, map[string]interface{}{})

	wrapped := &failingWorkflowReviewRepo{Repository: repo, failLookup: true}
	h := &Handlers{taskRepo: wrapped, sessionRepo: wrapped, logger: testLogger(t)}
	reloaded, err := repo.GetTaskSession(ctx, session.ID)
	require.NoError(t, err)
	response, err := h.enforceWorkflowCompletionReview(ctx, msg, target, reloaded, nil)
	require.NoError(t, err)
	assertWSError(t, response, ws.ErrorCodeInternalError)

	wrapped.failLookup = false
	wrapped.failOpen = true
	response, err = h.enforceWorkflowCompletionReview(ctx, msg, target, reloaded, nil)
	require.NoError(t, err)
	assertWSError(t, response, ws.ErrorCodeInternalError)
}
