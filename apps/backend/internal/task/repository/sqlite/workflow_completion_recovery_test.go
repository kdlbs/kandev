package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestWorkflowCompletionRecoveryReservedInvalidation(t *testing.T) {
	ctx := context.Background()
	repo, task := seedTaskTransferFixture(t)
	blocked, applied, err := repo.SaveWorkflowCompletionEvaluation(ctx, &models.WorkflowCompletionEvaluation{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, WorkflowID: task.WorkflowID,
		StepID: task.WorkflowStepID, State: models.WorkflowCompletionStateBlocked,
		EntryID: 1, PolicyUpdatedAt: time.Now().UTC(),
	}, 0)
	require.NoError(t, err)
	require.True(t, applied)
	requested, err := repo.RequestWorkflowCompletion(ctx, models.WorkflowCompletionRequest{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, OperationID: "reserved-invalidate-operation",
		PayloadDigest: "reserved-invalidate-digest", ExpectedVersion: blocked.Version,
	})
	require.NoError(t, err)
	require.Equal(t, models.WorkflowCompletionStateReserved, requested.Evaluation.State)

	operationID, err := repo.GetWorkflowCompletionOperationForVersion(ctx, task.ID, requested.Evaluation.Version)
	require.NoError(t, err)
	require.Equal(t, "reserved-invalidate-operation", operationID)

	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "reserved-invalidate-message", TaskID: task.ID, TaskSessionID: "session-running",
		TurnID: "turn-active", AuthorType: models.MessageAuthorUser,
		Content: "Address the new blocker before retrying",
	}))
	after, err := repo.GetWorkflowCompletionEvaluation(ctx, task.ID)
	require.NoError(t, err)
	require.Greater(t, after.CorrectionSequence, requested.Evaluation.CorrectionSequence)
	require.Greater(t, after.Version, requested.Evaluation.Version)
	require.Equal(t, models.WorkflowCompletionStateBlocked, after.State)
	require.Equal(t, "new_input", after.Reason)
	require.True(t, after.RetryAt.IsZero(), "a correction must require a fresh owner decision instead of automatic retry")
}

func TestWorkflowCompletionRecoveryListsDueIntentsAcrossRestart(t *testing.T) {
	ctx := context.Background()
	repo, task := seedTaskTransferFixture(t)
	blocked, applied, err := repo.SaveWorkflowCompletionEvaluation(ctx, &models.WorkflowCompletionEvaluation{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, WorkflowID: task.WorkflowID,
		StepID: task.WorkflowStepID, State: models.WorkflowCompletionStateBlocked,
		EntryID: 1, PolicyUpdatedAt: time.Now().UTC(),
	}, 0)
	require.NoError(t, err)
	require.True(t, applied)
	now := time.Now().UTC()
	blocked.State = models.WorkflowCompletionStateBlocked
	blocked.RetryAt = now.Add(-time.Minute)
	blocked.Expected = "checks pass"
	blocked.Observed = "checks pending"
	blocked.Action = "retry"
	saved, applied, err := repo.SaveWorkflowCompletionEvaluation(ctx, blocked, blocked.Version)
	require.NoError(t, err)
	require.True(t, applied)
	require.Equal(t, models.WorkflowCompletionStateBlocked, saved.State)

	reservedRequest, err := repo.RequestWorkflowCompletion(ctx, models.WorkflowCompletionRequest{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, OperationID: "due-reserved-operation",
		PayloadDigest: "due-reserved-digest", ExpectedVersion: saved.Version,
	})
	require.NoError(t, err)
	require.Equal(t, models.WorkflowCompletionStateReserved, reservedRequest.Evaluation.State)
	require.False(t, reservedRequest.Evaluation.RetryAt.IsZero())

	// Simulate a crash between reservation and publish: only the durable row
	// and operation receipt exist when a fresh repository/worker reads due work.
	restarted, err := NewWithDB(repo.DBX(), repo.DBX(), nil)
	require.NoError(t, err)
	due, err := restarted.ListDueWorkflowCompletionIntents(ctx, time.Now().UTC().Add(time.Second), 16)
	require.NoError(t, err)
	require.Len(t, due, 1)
	require.Equal(t, task.ID, due[0].TaskID)
	require.Equal(t, models.WorkflowCompletionStateReserved, due[0].State)
	operationID, err := restarted.GetWorkflowCompletionOperationForVersion(ctx, task.ID, due[0].Version)
	require.NoError(t, err)
	require.Equal(t, "due-reserved-operation", operationID)

	// A parked exhausted row is actionable but does not auto-run before its
	// retry boundary.
	exhausted := *saved
	exhausted.State = models.WorkflowCompletionStateExhausted
	exhausted.RetryAt = time.Now().UTC().Add(10 * time.Minute)
	_, err = restarted.DBX().ExecContext(ctx,
		`UPDATE task_workflow_completions SET state = ?, retry_at = ? WHERE task_id = ?`,
		exhausted.State, exhausted.RetryAt, task.ID)
	require.NoError(t, err)
	noDue, err := restarted.ListDueWorkflowCompletionIntents(ctx, time.Now().UTC(), 16)
	require.NoError(t, err)
	require.Empty(t, noDue)
}
