package orchestrator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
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
