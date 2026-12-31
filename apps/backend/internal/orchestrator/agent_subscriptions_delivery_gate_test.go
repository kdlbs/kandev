package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
)

type agentSubscriptionQueueErrorGetTaskRepo struct {
	Repository *sqliterepo.Repository
	taskID     string
	calls      int
}

func (r *agentSubscriptionQueueErrorGetTaskRepo) GetTask(
	ctx context.Context, taskID string,
) (*models.Task, error) {
	if taskID == r.taskID {
		r.calls++
		if r.calls == 2 {
			return nil, nil
		}
	}
	return r.Repository.GetTask(ctx, taskID)
}

func runWithTimeout(t *testing.T, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("synchronous memory-bus signal deadlocked on the delivery gate")
	}
}

func TestAgentSubscriptionDeliveryGateDoesNotDeadlockOnMissingSubscriberTask(t *testing.T) {
	fixture, subscription := newAgentSubscriptionDeliveryFixture(t, agentSubscriptionEventFailed)
	ctx := context.Background()
	_, changed, err := fixture.repo.RecordOccurrence(
		ctx, subscription.ID, agentSubscriptionEventFailed, "archived-failure",
	)
	require.NoError(t, err)
	require.True(t, changed)
	stale, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.NoError(t, fixture.repo.ArchiveTask(ctx, "t1"))

	eventBus := bus.NewMemoryEventBus(testLogger())
	fixture.service.eventBus = eventBus
	fixture.service.subscribeAgentSubscriptionEvents()
	reentrant := func(ctx context.Context, _ *bus.Event) error {
		return fixture.service.deliverAgentSubscriptionOccurrence(
			ctx, stale, agentSubscriptionEventFailed,
		)
	}
	_, err = eventBus.Subscribe(events.AgentSubscriptionChanged, reentrant)
	require.NoError(t, err)

	runWithTimeout(t, func() {
		require.NoError(t, eventBus.Publish(
			ctx, events.AgentSubscriptionChanged,
			bus.NewEvent(events.AgentSubscriptionChanged, "test", map[string]any{
				"subscriber_task_id": "t1", "subscriber_session_id": "s1",
			}),
		))
	})

	ended, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Equal(t, models.AgentSubscriptionStatusEnded, ended.Status)
}

func TestAgentSubscriptionDeliveryGateDoesNotDeadlockOnQueueErrorArchive(t *testing.T) {
	fixture, subscription := newAgentSubscriptionDeliveryFixture(t, agentSubscriptionEventFailed)
	ctx := context.Background()
	_, changed, err := fixture.repo.RecordOccurrence(
		ctx, subscription.ID, agentSubscriptionEventFailed, "queue-error-failure",
	)
	require.NoError(t, err)
	require.True(t, changed)
	stale, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	fixture.service.messageQueue = nil
	fixture.service.repo = newRepoDouble(&agentSubscriptionQueueErrorGetTaskRepo{
		Repository: fixture.repo, taskID: "t1",
	})

	eventBus := bus.NewMemoryEventBus(testLogger())
	fixture.service.eventBus = eventBus
	fixture.service.subscribeAgentSubscriptionEvents()
	reentrant := func(ctx context.Context, _ *bus.Event) error {
		return fixture.service.deliverAgentSubscriptionOccurrence(
			ctx, stale, agentSubscriptionEventFailed,
		)
	}
	_, err = eventBus.Subscribe(events.AgentSubscriptionChanged, reentrant)
	require.NoError(t, err)

	runWithTimeout(t, func() {
		fixture.service.onAgentSubscriptionSignal(ctx, "t1", "s1")
	})

	ended, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	require.Equal(t, models.AgentSubscriptionStatusEnded, ended.Status)
}
