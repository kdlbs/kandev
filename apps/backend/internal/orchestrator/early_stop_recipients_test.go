package orchestrator

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-TASKS-WORKFLOW-EARLY-STOP-002.3
func TestWorkflowEarlyStopHoldsWhileQueuedSiblingMessageIsDelivered(t *testing.T) {
	fixture := newEarlyStopFixture(t, "sibling-delivery", 2, wfmodels.EarlyStopThenUser)
	manager := fixture.service.agentManager.(*mockAgentManager)
	manager.isAgentRunning = true
	fixture.service.messageCreator = &repositoryBackedMessageCreator{
		mockMessageCreator: &mockMessageCreator{}, repo: fixture.repo,
	}
	peer := &models.TaskSession{
		ID: "early-stop-busy-sibling", TaskID: fixture.taskID,
		State: models.TaskSessionStateWaitingForInput,
	}
	require.NoError(t, fixture.repo.CreateTaskSession(fixture.ctx, peer))
	seedExecutorRunning(t, fixture.repo, peer.ID, fixture.taskID, "early-stop-exec-busy-sibling")
	peerStarted := time.Now().UTC().Add(-time.Minute)
	peerCompleted := peerStarted.Add(time.Second)
	require.NoError(t, fixture.repo.CreateTurn(fixture.ctx, &models.Turn{
		ID: "early-stop-busy-sibling-turn", TaskID: fixture.taskID, TaskSessionID: peer.ID,
		StartedAt: peerStarted, CompletedAt: &peerCompleted,
	}))
	_, err := fixture.service.messageQueue.QueueMessageWithMetadata(
		fixture.ctx, peer.ID, fixture.taskID, "Review this change", "", messagequeue.QueuedByAgent,
		false, nil, map[string]interface{}{messagequeue.MetadataSenderSessionID: fixture.session.ID},
	)
	require.NoError(t, err)
	require.False(t, fixture.endTurn(t))

	eventBus := bus.NewMemoryEventBus(testLogger())
	t.Cleanup(eventBus.Close)
	fixture.service.eventBus = eventBus
	fixture.service.subscribeAgentSubscriptionEvents()
	delivered := make(chan struct{}, 4)
	fixture.service.onQueuedMessageExecutionComplete = func() { delivered <- struct{}{} }
	identity, err := fixture.service.messageQueue.ResolveSessionIdentity(fixture.ctx, fixture.taskID, peer.ID)
	require.NoError(t, err)
	started, err := fixture.service.drainQueuedMessageForPromptableSessionForIdentity(fixture.ctx, identity)
	require.NoError(t, err)
	require.True(t, started)
	select {
	case <-delivered:
	case <-time.After(5 * time.Second):
		t.Fatal("the sibling message was not delivered")
	}

	fixture.service.evaluateWorkflowEarlyStop(fixture.ctx, fixture.taskID, fixture.session.ID)
	stored, err := fixture.repo.GetTaskSession(fixture.ctx, fixture.session.ID)
	require.NoError(t, err)
	record, ok := models.LoadWorkflowEarlyStopRecord(stored.Metadata)
	require.True(t, ok)
	require.True(t, record.Pending, "the stop must wait while the messaged sibling works")
	require.Zero(t, record.Count)
}
