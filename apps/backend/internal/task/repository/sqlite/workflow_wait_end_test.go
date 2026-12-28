package sqlite

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

// Dispatch and delivery rewrite updated_at after a wait settles, so the stored
// end must stay at the first write that left waiting.
func TestWorkflowWaitEndedAtFreezesAtFirstSettle(t *testing.T) {
	ctx := context.Background()
	repo, task := seedTaskTransferFixture(t)
	session, err := repo.GetTaskSession(ctx, "session-running")
	require.NoError(t, err)
	entryID := workflowOwnerSQLiteEntry(t, repo, task.ID)
	require.NoError(t, repo.SetTaskMetadataKey(ctx, task.ID, models.MetaKeyWorkflowSessionRoute,
		workflowOwnerSQLiteRoute(task.ID, task.WorkflowStepID, session.ID, entryID, 1)))
	now := time.Now().UTC().Truncate(time.Microsecond)
	request := &models.WorkflowWait{
		WaitID: "wait-ended", TaskID: task.ID, WorkspaceID: task.WorkspaceID,
		SessionID: session.ID, SessionIncarnationID: session.QueueIncarnationID,
		WorkflowID: task.WorkflowID, StepID: task.WorkflowStepID, EntryID: entryID, OwnerEpoch: 1,
		CandidateRef: "candidate-ended", Kind: "ci", SourceRef: "waitsrc_ended", SourceCursor: "head-ended",
		SourceGeneration: "head-ended", OperationID: "register-ended", PayloadDigest: "payload-ended",
		YieldTurnID: "turn-active", State: models.WorkflowWaitStateRegistered,
		Deadline: now.Add(2 * time.Hour), NextAttemptAt: now.Add(5 * time.Minute), CreatedAt: now, UpdatedAt: now,
	}
	storeWorkflowWaitSource(t, repo, request)
	_, inserted, err := repo.RegisterWorkflowWait(ctx, request)
	require.NoError(t, err)
	require.True(t, inserted)

	setState := func(state string, at time.Time) {
		t.Helper()
		_, err := repo.DB().ExecContext(ctx,
			`UPDATE workflow_waits SET state = ?, updated_at = ? WHERE wait_id = ?`,
			state, at, request.WaitID)
		require.NoError(t, err)
	}
	endedAt := func() sql.NullTime {
		t.Helper()
		var value sql.NullTime
		require.NoError(t, repo.DBX().GetContext(ctx, &value,
			repo.DBX().Rebind(`SELECT ended_at FROM workflow_waits WHERE wait_id = ?`), request.WaitID))
		return value
	}

	setState(models.WorkflowWaitStateWaiting, now.Add(time.Minute))
	require.False(t, endedAt().Valid, "a waiting wait has not ended")

	settled := now.Add(10 * time.Minute)
	setState(models.WorkflowWaitStateReady, settled)
	require.True(t, endedAt().Valid)
	require.True(t, endedAt().Time.Equal(settled), "ended_at = %v, want %v", endedAt().Time, settled)

	setState(models.WorkflowWaitStateDispatched, now.Add(3*time.Hour))
	require.True(t, endedAt().Time.Equal(settled), "later dispatch moved ended_at to %v", endedAt().Time)
}
