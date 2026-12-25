package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
)

func TestWorkflowReviewerReplyWait(t *testing.T) {
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	task, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	session, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	require.NoError(t, err)
	entry := workflowOwnerEntry(t, fixture.repo, task.ID)
	require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, task.ID, models.MetaKeyWorkflowSessionRoute,
		workflowOwnerRoute(task.ID, task.WorkflowStepID, session.ID, entry, 1)))
	now := time.Now().UTC().Truncate(time.Microsecond)
	turn := &models.Turn{ID: "turn-review-wait", TaskID: task.ID, TaskSessionID: session.ID, StartedAt: now}
	_, err = fixture.repo.CreateTurnWithStepStamp(ctx, turn)
	require.NoError(t, err)

	candidate, inserted, err := fixture.repo.CreateWorkflowReviewCandidate(ctx, &models.WorkflowReviewCandidate{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, WorkflowID: task.WorkflowID,
		SourceStepID: "step-implement", DestinationStepID: task.WorkflowStepID,
		SourceSessionID: session.ID, ReviewerSessionID: "session-review",
		LineageID: "lineage-review-wait", SourceSignalID: "signal-review-wait",
		ReviewState: models.WorkflowReviewStateRequested, InputDigest: "review-wait-digest",
	})
	require.NoError(t, err)
	require.True(t, inserted)

	source, err := fixture.repo.UpsertWorkflowWaitSource(ctx, &models.WorkflowWaitSource{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
		SessionIncarnationID: session.QueueIncarnationID, Kind: "reviewer_reply",
		CandidateRef: candidate.CandidateRef, SourceGeneration: models.WorkflowReviewWaitGeneration(candidate),
		Label: "Review request " + candidate.RequestID, Cursor: models.WorkflowReviewWaitCursor(candidate),
		ExpiresAt: now.Add(time.Hour),
	}, now)
	require.NoError(t, err)
	wait := &models.WorkflowWait{
		WaitID: "wait-review-reply", TaskID: task.ID, WorkspaceID: task.WorkspaceID,
		SessionID: session.ID, SessionIncarnationID: session.QueueIncarnationID,
		WorkflowID: task.WorkflowID, StepID: task.WorkflowStepID, EntryID: entry, OwnerEpoch: 1,
		CandidateRef: candidate.CandidateRef, Kind: "reviewer_reply",
		SourceRef: source.SourceRef, SourceLabel: source.Label,
		SourceGeneration: source.SourceGeneration, SourceCursor: source.Cursor,
		OperationID: "register-review-wait", PayloadDigest: "payload-review-wait",
		YieldTurnID: turn.ID, State: models.WorkflowWaitStateRegistered,
		Deadline: now.Add(2 * time.Hour), NextAttemptAt: now.Add(-time.Second), CreatedAt: now, UpdatedAt: now,
	}
	_, inserted, err = fixture.repo.RegisterWorkflowWait(ctx, wait)
	require.NoError(t, err)
	require.True(t, inserted)
	githubService := &mockGitHubService{}
	fixture.svc.SetGitHubService(githubService)
	queueRepository, err := messagequeue.NewSQLiteRepository(fixture.repo.DBX(), fixture.repo.DBX())
	require.NoError(t, err)
	fixture.svc.messageQueue = messagequeue.NewService(queueRepository, messagequeue.DefaultMaxPerSession, testLogger())

	// Due fallback for reviewer_reply must read the review candidate directly,
	// not trigger PR sync/reconciliation or falsely supersede the wait.
	fixture.svc.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, fixture.svc))
	stored, err := fixture.repo.GetWorkflowWait(ctx, task.ID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateRegistered, stored.State)
	require.Equal(t, 1, stored.Evaluations)
	require.Zero(t, githubService.triggerPRSyncAllCalls)
	entries, err := fixture.svc.messageQueue.ListEntries(ctx, session.ID)
	require.NoError(t, err)
	require.Empty(t, entries)

	// A real reviewer reply records candidate evidence and updates its cursor;
	// the next due fallback delivers one wake with bounded content.
	time.Sleep(2 * time.Millisecond)
	_, err = fixture.repo.RecordWorkflowReviewMessage(ctx, candidate.CandidateRef, candidate.RequestID,
		"session-review", &models.WorkflowReviewMessage{
			Version: 1, Kind: models.WorkflowReviewKindReply,
			RequestID: candidate.RequestID, CandidateRef: candidate.CandidateRef,
		})
	require.NoError(t, err)
	_, err = fixture.repo.DB().ExecContext(ctx,
		`UPDATE workflow_waits SET next_attempt_at = ? WHERE wait_id = ?`,
		time.Now().UTC().Add(-time.Second), wait.WaitID)
	require.NoError(t, err)
	fixture.svc.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, fixture.svc))
	stored, err = fixture.repo.GetWorkflowWait(ctx, task.ID, wait.WaitID)
	require.NoError(t, err)
	require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
	require.Zero(t, githubService.triggerPRSyncAllCalls)
	entries, err = fixture.svc.messageQueue.ListEntries(ctx, session.ID)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Contains(t, entries[0].Content, "review state")
	require.Contains(t, entries[0].Content, "does not complete the workflow step")
}
