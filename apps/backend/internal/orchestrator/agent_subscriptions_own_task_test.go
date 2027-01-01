package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
)

func TestAgentSubscriptionOwnTaskAdmissionStateExcludesWatcher(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "s1", models.TaskSessionStateRunning, "",
	))

	_, _, state, detail, err := fixture.service.AdmitAgentSubscriptionWithState(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetTask,
		TargetKey:  "task:t1", TargetTaskID: "t1", Mode: models.AgentSubscriptionModeObserve,
		Events: []string{agentSubscriptionEventSettled},
	})
	require.NoError(t, err)
	require.Equal(t, agentSubscriptionStateWaiting, state,
		"a running watcher must not make its own task target appear running")
	require.Equal(t, "No sessions.", detail)
}

// @covers AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.1, AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.2
func TestAgentSubscriptionOwnTaskExcludesWatcherFromSettledCycle(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "sibling", TaskID: "t1", State: models.TaskSessionStateRunning,
	}))
	createOwnTaskSettledTurn(t, fixture.repo, "t1", "s1", "watcher-initial", 0)

	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetTask,
		TargetKey:  "task:t1", TargetTaskID: "t1", Mode: models.AgentSubscriptionModeObserve,
		Events: []string{agentSubscriptionEventSettled},
	})
	require.NoError(t, err)

	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "sibling", models.TaskSessionStateWaitingForInput, "",
	))
	createOwnTaskSettledTurn(t, fixture.repo, "t1", "sibling", "sibling-first", 1)
	require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(ctx, "t1", "sibling"))
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, stored.WakeCount)
	firstCycle := stored.Occurrences[agentSubscriptionEventSettled].LastKey
	require.NotEmpty(t, firstCycle)

	for i, turnID := range []string{"watcher-next", "watcher-again"} {
		clearOwnTaskWatcherQueue(t, fixture, ctx)
		require.NoError(t, fixture.repo.UpdateTaskSessionState(
			ctx, "s1", models.TaskSessionStateWaitingForInput, "",
		))
		createOwnTaskSettledTurn(t, fixture.repo, "t1", "s1", turnID, 2+i)
		require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(ctx, "t1", "s1"))
		stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
		require.NoError(t, err)
		require.EqualValues(t, 1, stored.WakeCount, "watcher turns must not change its own task cycle")
		require.Equal(t, firstCycle, stored.Occurrences[agentSubscriptionEventSettled].LastKey)
	}

	createOwnTaskSettledTurn(t, fixture.repo, "t1", "sibling", "sibling-next", 4)
	require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(ctx, "t1", "sibling"))
	stored, err = fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 2, stored.WakeCount)
	require.NotEqual(t, firstCycle, stored.Occurrences[agentSubscriptionEventSettled].LastKey)
}

// @covers AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.1
func TestAgentSubscriptionOwnTaskAdmissionBaselineExcludesWatcher(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "sibling", TaskID: "t1", State: models.TaskSessionStateWaitingForInput,
	}))
	createOwnTaskSettledTurn(t, fixture.repo, "t1", "s1", "watcher-initial", 0)
	createOwnTaskSettledTurn(t, fixture.repo, "t1", "sibling", "sibling-settled", 1)

	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetTask,
		TargetKey:  "task:t1", TargetTaskID: "t1", Mode: models.AgentSubscriptionModeObserve,
		Events: []string{agentSubscriptionEventSettled},
	})
	require.NoError(t, err)
	createOwnTaskSettledTurn(t, fixture.repo, "t1", "s1", "watcher-after-admission", 2)
	require.NoError(t, fixture.service.evaluateAgentSubscriptionSession(ctx, "t1", "s1"))

	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Zero(t, stored.WakeCount, "admission records the existing sibling cycle without the watcher")

	require.NoError(t, fixture.repo.CreateMessage(ctx, &models.Message{
		ID: "watcher-question", TaskID: "t1", TaskSessionID: "s1",
		TurnID:     "watcher-after-admission",
		AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeClarificationRequest,
		Content: "Continue?", RequestsInput: true,
		Metadata: map[string]interface{}{"pending_id": "watcher-pending"},
	}))
	inputBaselineWithWatcher, err := fixture.service.agentSubscriptionTaskAdmissionBaseline(
		ctx, "t1", agentSubscriptionEventNeedsInput, "",
	)
	require.NoError(t, err)
	require.Contains(t, inputBaselineWithWatcher.SeenKeys, "s1:watcher-pending")
	inputBaseline, err := fixture.service.agentSubscriptionTaskAdmissionBaseline(
		ctx, "t1", agentSubscriptionEventNeedsInput, "s1",
	)
	require.NoError(t, err)
	require.Empty(t, inputBaseline.LastKey)
	require.Empty(t, inputBaseline.SeenKeys)

	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "s1", models.TaskSessionStateFailed, "",
	))
	failedAt := time.Now().UTC().Add(5 * time.Second)
	require.NoError(t, fixture.repo.CreateTurn(ctx, &models.Turn{
		ID: "watcher-failed-turn", TaskID: "t1", TaskSessionID: "s1",
		StartedAt: failedAt, CompletedAt: timePointer(failedAt.Add(time.Second)),
		Metadata: map[string]interface{}{models.TurnMetaKeyErrorTerminated: true},
	}))
	failureBaselineWithWatcher, err := fixture.service.agentSubscriptionTaskAdmissionBaseline(
		ctx, "t1", agentSubscriptionEventFailed, "",
	)
	require.NoError(t, err)
	require.Contains(t, failureBaselineWithWatcher.SeenKeys, "s1:watcher-failed-turn")
	failureBaseline, err := fixture.service.agentSubscriptionTaskAdmissionBaseline(
		ctx, "t1", agentSubscriptionEventFailed, "s1",
	)
	require.NoError(t, err)
	require.Empty(t, failureBaseline.LastKey)
	require.Empty(t, failureBaseline.SeenKeys)
}

// @covers AC-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001.3
func TestAgentSubscriptionOwnTaskIgnoresWatcherInputAndFailure(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "s1", models.TaskSessionStateRunning, "",
	))
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "sibling", TaskID: "t1", State: models.TaskSessionStateRunning,
	}))
	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetTask,
		TargetKey:  "task:t1", TargetTaskID: "t1", Mode: models.AgentSubscriptionModeObserve,
		Events: []string{agentSubscriptionEventNeedsInput, agentSubscriptionEventFailed},
	})
	require.NoError(t, err)

	require.NoError(t, fixture.service.recordAgentSubscriptionNeedsInput(ctx, "t1", "s1", "watcher-question", "question"))
	require.NoError(t, fixture.service.recordAgentSubscriptionNeedsInput(ctx, "t1", "sibling", "sibling-question", "question"))
	require.NoError(t, fixture.service.recordAgentSubscriptionFailure(ctx, "t1", "s1", "watcher-failure"))
	require.NoError(t, fixture.service.recordAgentSubscriptionFailure(ctx, "t1", "sibling", "sibling-failure"))

	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.EqualValues(t, 2, stored.WakeCount, "only the sibling's input and failure should be recorded")
	require.Equal(t, "sibling:sibling-question", stored.Occurrences[agentSubscriptionEventNeedsInput].LastKey)
	require.Equal(t, "sibling:sibling-failure", stored.Occurrences[agentSubscriptionEventFailed].LastKey)
}

func createOwnTaskSettledTurn(
	t *testing.T,
	repo *sqliterepo.Repository,
	taskID, sessionID, turnID string,
	seconds int,
) {
	t.Helper()
	startedAt := time.Now().UTC().Add(time.Duration(seconds) * time.Second)
	require.NoError(t, repo.CreateTurn(context.Background(), &models.Turn{
		ID: turnID, TaskID: taskID, TaskSessionID: sessionID,
		StartedAt: startedAt, CompletedAt: timePointer(startedAt.Add(time.Second)),
	}))
}

func clearOwnTaskWatcherQueue(
	t *testing.T,
	fixture *lifecycleDeliveryFixture,
	ctx context.Context,
) {
	t.Helper()
	identity, err := fixture.service.messageQueue.ResolveSessionIdentity(ctx, "t1", "s1")
	require.NoError(t, err)
	entries, err := fixture.service.messageQueue.ListEntries(ctx, "s1")
	require.NoError(t, err)
	for _, entry := range entries {
		_, err := fixture.service.messageQueue.RemoveEntryForSession(ctx, identity, entry.ID)
		if errors.Is(err, messagequeue.ErrEntryNotFound) {
			continue
		}
		require.NoError(t, err)
	}
}
