package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestGetCurrentWorkflowWaitForTaskProjectsOnlyPrimaryRecipient(t *testing.T) {
	ctx := context.Background()
	repo, task := seedTaskTransferFixture(t)
	session, err := repo.GetTaskSession(ctx, "session-running")
	require.NoError(t, err)
	entryID := workflowOwnerSQLiteEntry(t, repo, task.ID)
	require.NoError(t, repo.SetTaskMetadataKey(ctx, task.ID, models.MetaKeyWorkflowSessionRoute,
		workflowOwnerSQLiteRoute(task.ID, task.WorkflowStepID, session.ID, entryID, 1)))
	now := time.Now().UTC().Truncate(time.Microsecond)
	request := &models.WorkflowWait{
		WaitID: "wait-primary", TaskID: task.ID, WorkspaceID: task.WorkspaceID,
		SessionID: session.ID, SessionIncarnationID: session.QueueIncarnationID,
		WorkflowID: task.WorkflowID, StepID: task.WorkflowStepID, EntryID: entryID, OwnerEpoch: 1,
		CandidateRef: "candidate-primary", Kind: "ci", SourceRef: "waitsrc_opaque", SourceCursor: "head-primary",
		SourceGeneration: "head-primary", OperationID: "register-primary", PayloadDigest: "payload-primary",
		YieldTurnID: "turn-active", State: models.WorkflowWaitStateRegistered,
		Deadline: now.Add(2 * time.Hour), NextAttemptAt: now.Add(5 * time.Minute), CreatedAt: now, UpdatedAt: now,
	}
	storeWorkflowWaitSource(t, repo, request)
	_, inserted, err := repo.RegisterWorkflowWait(ctx, request)
	require.NoError(t, err)
	require.True(t, inserted)

	projected, err := repo.GetCurrentWorkflowWaitForTask(ctx, task.ID)
	require.NoError(t, err)
	require.NotNil(t, projected)
	require.Equal(t, request.WaitID, projected.WaitID)

	_, err = repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET state = ? WHERE wait_id = ?`,
		models.WorkflowWaitStateWaiting, request.WaitID)
	require.NoError(t, err)
	projected, err = repo.GetCurrentWorkflowWaitForTask(ctx, task.ID)
	require.NoError(t, err)
	require.NotNil(t, projected)
	require.Equal(t, models.WorkflowWaitStateWaiting, projected.State)

	_, err = repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET state = ? WHERE wait_id = ?`,
		models.WorkflowWaitStateReady, request.WaitID)
	require.NoError(t, err)
	projected, err = repo.GetCurrentWorkflowWaitForTask(ctx, task.ID)
	require.NoError(t, err)
	require.Nil(t, projected)
}
