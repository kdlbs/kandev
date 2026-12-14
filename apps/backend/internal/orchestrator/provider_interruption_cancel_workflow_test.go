package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// @covers AC-PLATFORM-INTERRUPTION-CONTINUATION-002.2
// @covers AC-PLATFORM-INTERRUPTION-CONTINUATION-003.5
func TestCancelAgentConfirmedContinuationKeepsWorkflowStep(t *testing.T) {
	ctx := context.Background()
	svc, entry := acceptedContinuationFixture(t)
	executionID, generation := acceptedContinuationIdentity(t, entry)
	svc.handleAgentStreamEvent(ctx, continuationActivityPayload(
		streams.EventTypeMessageChunk, executionID, generation,
		lifecycle.AgentStreamEventData{Text: "resumed work"},
	))
	requireConfirmedContinuationStatus(t, latestRetryStatus(t, svc))

	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, "t1", v1.TaskStateInProgress)
	svc.SetWorkflowStepGetter(cancelCompletionStepGetter(true, false))
	svc.taskRepo = taskRepo
	seededSession, err := svc.repo.GetTaskSession(ctx, "s1")
	require.NoError(t, err)
	seededSession.State = models.TaskSessionStateRunning
	require.NoError(t, svc.repo.UpdateTaskSession(ctx, seededSession))

	require.NoError(t, svc.CancelAgent(ctx, "s1"))

	task, err := svc.repo.GetTask(ctx, "t1")
	require.NoError(t, err)
	require.Equal(t, "step1", task.WorkflowStepID,
		"cancelling a confirmed continuation must not trigger on_turn_complete")
	session, err := svc.repo.GetTaskSession(ctx, "s1")
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
	require.True(t, hasRecoveryDisposition(t, svc, stopReasonCancelled),
		"the continuation cancellation disposition must remain available")
}

// @covers AC-PLATFORM-INTERRUPTION-CONTINUATION-002.2
func TestContinuationSettlementSkipsReplacedTurn(t *testing.T) {
	ctx := context.Background()
	svc, entry := acceptedContinuationFixture(t)
	executionID, generation := acceptedContinuationIdentity(t, entry)
	svc.handleAgentStreamEvent(ctx, continuationActivityPayload(
		streams.EventTypeMessageChunk, executionID, generation,
		lifecycle.AgentStreamEventData{Text: "resumed work"},
	))
	installInterruptionTurnService(t, svc)
	now := time.Now().UTC()
	require.NoError(t, svc.repo.(*sqliterepo.Repository).CreateTurn(ctx, &models.Turn{
		ID: "successor-turn", TaskID: "t1", TaskSessionID: "s1",
		StartedAt: now, CreatedAt: now, UpdatedAt: now,
	}))
	session, err := svc.repo.GetTaskSession(ctx, "s1")
	require.NoError(t, err)
	session.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, svc.repo.UpdateTaskSession(ctx, session))

	svc.settleCancelledContinuationLocked(ctx, "t1", "s1", entry,
		cancellationIdentity{turnID: "cancelled-turn"})

	require.False(t, hasRecoveryDisposition(t, svc, stopReasonCancelled),
		"settlement must not act on a successor turn")
	active, err := svc.turnService.GetActiveTurn(ctx, "s1")
	require.NoError(t, err)
	require.Equal(t, "successor-turn", active.ID, "settlement must not close the successor turn")
}
