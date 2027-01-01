package orchestrator

import (
	"context"
	"errors"
	"testing"

	agent "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/dto"
	"github.com/stretchr/testify/require"
)

type recoverySummaryTestBus struct {
	bus.EventBus
	failNext bool
}

func (b *recoverySummaryTestBus) Publish(ctx context.Context, subject string, event *bus.Event) error {
	if b.failNext && event.Type == events.TaskSessionRecoverySummaryChanged {
		b.failNext = false
		return errors.New("test publication failure")
	}
	return b.EventBus.Publish(ctx, subject, event)
}

func TestRemoteContinuityStorageUpdateRetriesPublishing(t *testing.T) {
	ctx := context.Background()
	fixture := newRecoveryProjectionFixture(t, "storage-notification")
	eventBus := &recoverySummaryTestBus{EventBus: bus.NewMemoryEventBus(testLogger())}
	manager := &runtimeStorageObservationAgent{
		mockAgentManager: &mockAgentManager{}, ok: true,
		observation: agent.RuntimeStorageObservation{SessionID: fixture.sessionID, WritePressure: true},
	}
	service := &Service{repo: fixture.repo, agentManager: manager, eventBus: eventBus, logger: testLogger()}
	service.subscribeRuntimeRecoveryEvents()
	var updates []dto.RecoverySummaryDTO
	_, err := eventBus.Subscribe(events.BuildSessionRecoverySummarySubject(fixture.sessionID), func(_ context.Context, event *bus.Event) error {
		updates = append(updates, event.Data.(dto.RecoverySummaryDTO))
		return nil
	})
	require.NoError(t, err)
	publishStorage := func() {
		subject := events.BuildSessionRuntimeStorageSubject(fixture.sessionID)
		require.NoError(t, eventBus.Publish(ctx, subject, bus.NewEvent(subject, "test", manager.observation)))
	}
	publishStorage()
	require.Len(t, updates, 1)
	require.True(t, updates[0].SendBlocked)
	manager.observation.WritePressure = false
	eventBus.failNext = true
	publishStorage()
	require.Len(t, updates, 1)
	publishStorage()
	require.Len(t, updates, 2)
	require.False(t, updates[1].SendBlocked)
	require.Greater(t, updates[1].Revision, updates[0].Revision)
}

func TestRemoteContinuityGenerationSurvivesClockRollback(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	initial, err := repo.ReserveRemoteRecoveryGeneration(ctx, 2000)
	require.NoError(t, err)
	require.Equal(t, uint64(2000), initial)
	next, err := repo.ReserveRemoteRecoveryGeneration(ctx, 1000)
	require.NoError(t, err)
	require.Equal(t, initial+1, next)
}
