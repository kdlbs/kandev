package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

// newSiblingWatchFixture makes s1 watch "worker", the primary session of the
// same task.
func newSiblingWatchFixture(t *testing.T) (*lifecycleDeliveryFixture, *models.AgentSubscription) {
	t.Helper()
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "worker", TaskID: "t1", State: models.TaskSessionStateWaitingForInput,
	}))
	require.NoError(t, fixture.repo.SetSessionPrimary(ctx, "worker"))
	subscription, _, err := fixture.repo.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetSession, TargetKey: "session:worker",
		TargetTaskID: "t1", TargetSessionID: "worker",
		Events: []string{agentSubscriptionEventSettled},
	}, agentSubscriptionMaxActive)
	require.NoError(t, err)
	return fixture, subscription
}

func TestAgentSubscriptionWakeStaysWithSubscriberWhenTargetIsPrimary(t *testing.T) {
	fixture, subscription := newSiblingWatchFixture(t)
	ctx := context.Background()
	recorded, changed, err := fixture.repo.RecordOccurrence(
		ctx, subscription.ID, agentSubscriptionEventSettled, "turn-1",
	)
	require.NoError(t, err)
	require.True(t, changed)
	occurrenceID := recorded.Occurrences[agentSubscriptionEventSettled].Pending.OccurrenceID
	queued := fixture.reserve(t, agentSubscriptionQueueMetadata(
		recorded, agentSubscriptionEventSettled, occurrenceID, false,
	))
	_, changed, err = fixture.repo.MarkOccurrenceQueued(
		ctx, subscription.ID, agentSubscriptionEventSettled, occurrenceID, "s1", queued.ID, time.Now().UTC(),
	)
	require.NoError(t, err)
	require.True(t, changed)

	fixture.execute(t, queued)

	require.Equal(t, 1, fixture.calls, "the subscriber receives the wake")
	require.Zero(t, fixture.service.messageQueue.GetStatus(ctx, "worker").Count,
		"the watched session must not receive its own wake")
}

func TestAgentSubscriptionFallbackWakeReselectsWhenRecipientEndsBeforeDispatch(t *testing.T) {
	fixture, subscription := newSiblingWatchFixture(t)
	ctx := context.Background()
	recorded, changed, err := fixture.repo.RecordOccurrence(
		ctx, subscription.ID, agentSubscriptionEventSettled, "turn-1",
	)
	require.NoError(t, err)
	require.True(t, changed)
	occurrenceID := recorded.Occurrences[agentSubscriptionEventSettled].Pending.OccurrenceID
	queued := fixture.reserve(t, agentSubscriptionQueueMetadata(
		recorded, agentSubscriptionEventSettled, occurrenceID, false,
	))
	_, changed, err = fixture.repo.MarkOccurrenceQueued(
		ctx, subscription.ID, agentSubscriptionEventSettled, occurrenceID, "s1", queued.ID, time.Now().UTC(),
	)
	require.NoError(t, err)
	require.True(t, changed)

	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "replacement", TaskID: "t1", State: models.TaskSessionStateWaitingForInput,
	}))
	seedExecutorRunning(t, fixture.repo, "replacement", "t1", "exec-replacement")
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "s1", models.TaskSessionStateCompleted, "",
	))

	fixture.execute(t, queued)

	require.Zero(t, fixture.service.messageQueue.GetStatus(ctx, "worker").Count,
		"the watched primary never receives the wake")
	require.NotContains(t, fixture.callExecutionIDs, "exec-1", "the completed subscriber is not prompted")
	require.Equal(t, 1, fixture.service.messageQueue.GetStatus(ctx, "replacement").Count,
		"the wake is requeued for the replacement recipient")
	replacementIdentity, resolveErr := fixture.service.messageQueue.ResolveSessionIdentity(ctx, "t1", "replacement")
	require.NoError(t, resolveErr)
	require.NoError(t, fixture.service.messageQueue.SetAutoRunForSession(ctx, replacementIdentity, true))
	replacementQueued, ok, _, reserveErr := fixture.service.messageQueue.ReserveQueuedWithAutoRunForSession(
		ctx, replacementIdentity,
	)
	require.NoError(t, reserveErr)
	require.True(t, ok)
	fixture.executeForSession(t, "replacement", replacementQueued)

	require.Equal(t, 1, fixture.calls, "the pending occurrence is delivered exactly once")
	require.Equal(t, []string{"exec-replacement"}, fixture.callExecutionIDs)
	require.Zero(t, fixture.service.messageQueue.GetStatus(ctx, "replacement").Count)
}

func TestAgentSubscriptionFallbackWakeReturnsToPendingWithoutEligibleRecipient(t *testing.T) {
	fixture, subscription := newSiblingWatchFixture(t)
	ctx := context.Background()
	recorded, changed, err := fixture.repo.RecordOccurrence(
		ctx, subscription.ID, agentSubscriptionEventSettled, "turn-1",
	)
	require.NoError(t, err)
	require.True(t, changed)
	occurrenceID := recorded.Occurrences[agentSubscriptionEventSettled].Pending.OccurrenceID
	queued := fixture.reserve(t, agentSubscriptionQueueMetadata(
		recorded, agentSubscriptionEventSettled, occurrenceID, false,
	))
	_, changed, err = fixture.repo.MarkOccurrenceQueued(
		ctx, subscription.ID, agentSubscriptionEventSettled, occurrenceID, "s1", queued.ID, time.Now().UTC(),
	)
	require.NoError(t, err)
	require.True(t, changed)
	require.NoError(t, fixture.repo.UpdateTaskSessionState(
		ctx, "s1", models.TaskSessionStateCompleted, "",
	))

	fixture.execute(t, queued)

	require.Zero(t, fixture.calls)
	require.Zero(t, fixture.service.messageQueue.GetStatus(ctx, "worker").Count,
		"the watched primary is not used as a fallback")
	require.Zero(t, fixture.service.messageQueue.GetStatus(ctx, "s1").Count,
		"the completed recipient queue is not retried")
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	pending := stored.Occurrences[agentSubscriptionEventSettled].Pending
	require.NotNil(t, pending)
	require.Equal(t, models.AgentSubscriptionPendingStatePending, pending.State)
	require.Empty(t, pending.EntryID)
	require.Empty(t, pending.RecipientSessionID)
}

func TestAgentSubscriptionFallbackNeverSelectsWatchedSession(t *testing.T) {
	fixture, subscription := newSiblingWatchFixture(t)
	ctx := context.Background()
	require.NoError(t, fixture.repo.UpdateTaskSessionState(ctx, "s1", models.TaskSessionStateCompleted, ""))

	_, err := fixture.service.agentSubscriptionRecipient(ctx, subscription)
	require.ErrorIs(t, err, errTaskPRNoPromptableSession)

	require.NoError(t, fixture.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "replacement", TaskID: "t1", State: models.TaskSessionStateIdle,
	}))
	recipient, err := fixture.service.agentSubscriptionRecipient(ctx, subscription)
	require.NoError(t, err)
	require.Equal(t, "replacement", recipient.ID)

	ownTask := *subscription
	ownTask.TargetKind = models.AgentSubscriptionTargetTask
	ownTask.TargetSessionID = ""
	_, err = fixture.service.agentSubscriptionRecipient(ctx, &ownTask)
	require.ErrorIs(t, err, errTaskPRNoPromptableSession)
}
