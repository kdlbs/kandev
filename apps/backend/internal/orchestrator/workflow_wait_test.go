package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestWorkflowWait(t *testing.T) {
	t.Run("wait-1/over_one_hundred_mixed_waits_drain_without_duplicate_wakes", testWorkflowWaitRecoveryFairness)
	cases := []struct {
		name           string
		engine         bool
		requiresSignal bool
		settled        bool
	}{
		{name: "legacy auto-advance", requiresSignal: false},
		{name: "legacy explicit signal", requiresSignal: true},
		{name: "engine auto-advance", engine: true, requiresSignal: false},
		{name: "engine explicit signal", engine: true, requiresSignal: true},
		{name: "settled wait before engine callback", engine: true, settled: true},
	}
	for _, tc := range cases {
		t.Run("wait-1/"+tc.name, func(t *testing.T) {
			transitioned, step, sessionState := runWorkflowWaitCompletion(t, tc, true)
			require.False(t, transitioned, "yielded turn must not complete its workflow step")
			require.Equal(t, "step-a", step)
			require.Equal(t, models.TaskSessionStateWaitingForInput, sessionState)

			control, controlStep, _ := runWorkflowWaitCompletion(t, tc, false)
			require.True(t, control, "the same configured step must be able to advance without a wait")
			require.Equal(t, "step-review", controlStep)
		})
	}
}

func runWorkflowWaitCompletion(
	t *testing.T,
	tc struct {
		name           string
		engine         bool
		requiresSignal bool
		settled        bool
	},
	registerWait bool,
) (bool, string, models.TaskSessionState) {
	t.Helper()
	ctx := context.Background()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	configureReviewDestination(t, fixture, "step-review", "Review the change.")
	fixture.stepGetter.steps["step-a"].AutoAdvanceRequiresSignal = tc.requiresSignal
	if tc.engine {
		fixture.svc.initWorkflowEngine()
	}
	task, err := fixture.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	session, err := fixture.repo.GetTaskSession(ctx, fixture.current.ID)
	require.NoError(t, err)
	entryID := workflowOwnerEntry(t, fixture.repo, task.ID)
	require.NoError(t, fixture.repo.SetTaskMetadataKey(ctx, task.ID, models.MetaKeyWorkflowSessionRoute,
		workflowOwnerRoute(task.ID, task.WorkflowStepID, session.ID, entryID, 1)))
	turn := &models.Turn{
		ID: "turn-yielded", TaskID: task.ID, TaskSessionID: session.ID,
		StartedAt: time.Now().UTC(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	_, err = fixture.repo.CreateTurnWithStepStamp(ctx, turn)
	require.NoError(t, err)
	if tc.requiresSignal && !registerWait {
		_, claimed, claimErr := fixture.repo.ClaimStepCompletionSignal(ctx, task.ID, session.ID,
			models.PendingStepCompletionSignal{
				StepID: task.WorkflowStepID, WorkflowStepTransitionID: &entryID, SourceTurnID: turn.ID,
				WorkflowSessionOwnerEpoch: 1, Summary: "ready",
			})
		require.NoError(t, claimErr)
		require.True(t, claimed)
	}
	if registerWait {
		now := time.Now().UTC().Truncate(time.Microsecond)
		source, sourceErr := fixture.repo.UpsertWorkflowWaitSource(ctx, &models.WorkflowWaitSource{
			TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
			SessionIncarnationID: session.QueueIncarnationID, Kind: "ci", CandidateRef: "candidate-test",
			SourceGeneration: "head-test", Label: "CI candidate", Cursor: "head-test", ExpiresAt: now.Add(time.Hour),
		}, now)
		require.NoError(t, sourceErr)
		_, inserted, registerErr := fixture.repo.RegisterWorkflowWait(ctx, &models.WorkflowWait{
			WaitID: "wait-yielded", TaskID: task.ID, WorkspaceID: task.WorkspaceID,
			SessionID: session.ID, SessionIncarnationID: session.QueueIncarnationID,
			WorkflowID: task.WorkflowID, StepID: task.WorkflowStepID, EntryID: entryID, OwnerEpoch: 1,
			CandidateRef: "candidate-test", Kind: "ci", SourceRef: source.SourceRef,
			SourceGeneration: "head-test", SourceCursor: "head-test",
			OperationID: "register-yielded", PayloadDigest: "payload-yielded",
			YieldTurnID: turn.ID, State: models.WorkflowWaitStateRegistered, Deadline: now.Add(time.Hour),
			NextAttemptAt: now.Add(time.Minute), CreatedAt: now, UpdatedAt: now,
		})
		require.NoError(t, registerErr)
		require.True(t, inserted)
		if tc.settled {
			_, err := fixture.repo.DB().ExecContext(ctx,
				`UPDATE workflow_waits SET state = ? WHERE wait_id = ?`, models.WorkflowWaitStateReady, "wait-yielded")
			require.NoError(t, err)
		}
	}
	require.NoError(t, fixture.repo.CompleteTurn(ctx, turn.ID))
	task, err = fixture.repo.GetTask(ctx, task.ID)
	require.NoError(t, err)
	session, err = fixture.repo.GetTaskSession(ctx, session.ID)
	require.NoError(t, err)
	completionCtx := models.WithWorkflowCompletionTurnID(ctx, task.ID, session.ID, turn.ID)
	var transitioned bool
	if tc.engine {
		transitioned = fixture.svc.processOnTurnCompleteViaEngineWithCause(
			completionCtx, task.ID, session, turnCompletionCauseAgentTurn,
		)
	} else {
		transitioned = fixture.svc.processOnTurnCompleteWithCause(
			completionCtx, task, session, turnCompletionCauseAgentTurn,
		)
	}
	updatedTask, err := fixture.repo.GetTask(ctx, task.ID)
	require.NoError(t, err)
	updatedSession, err := fixture.repo.GetTaskSession(ctx, session.ID)
	require.NoError(t, err)
	return transitioned, updatedTask.WorkflowStepID, updatedSession.State
}
