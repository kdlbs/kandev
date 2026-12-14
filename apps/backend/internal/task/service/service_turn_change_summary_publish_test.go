package service

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type turnChangeSummaryPublishRepository struct {
	repository.TurnChangesRepository
	changeSet    models.TurnChangeSet
	repositories []*models.TurnRepositoryChangeSet
}

func (r *turnChangeSummaryPublishRepository) GetTurnChangeSet(context.Context, string, string, string) (*models.TurnChangeSet, error) {
	changeSet := r.changeSet
	return &changeSet, nil
}

func (r *turnChangeSummaryPublishRepository) ListTurnRepositoryChanges(context.Context, string) ([]*models.TurnRepositoryChangeSet, error) {
	return r.repositories, nil
}

func TestPublishTurnChangeSummaryDeliversLatestSettledRevision(t *testing.T) {
	log, err := logger.NewFromZap(zap.NewNop())
	require.NoError(t, err)
	eventBus := bus.NewMemoryEventBus(log)
	repository := &turnChangeSummaryPublishRepository{changeSet: models.TurnChangeSet{
		ID: "set-1", TaskID: "task-1", TaskSessionID: "session-1", TurnID: "turn-1",
		Revision: 3, Availability: models.TurnChangeAvailabilityPending,
	}}
	service := &Service{turnChanges: repository, eventBus: eventBus}
	received := make(chan turnChangeSummaryEvent, 2)
	subscription, err := eventBus.Subscribe(events.SessionTurnChangesUpdated, func(_ context.Context, event *bus.Event) error {
		payload := event.Data.(map[string]interface{})
		received <- payload["change_set"].(turnChangeSummaryEvent)
		return nil
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = subscription.Unsubscribe() })

	ctx := context.Background()
	require.NoError(t, service.PublishTurnChangeSummary(ctx, "task-1", "session-1", "set-1"))
	require.Equal(t, models.TurnChangeAvailabilityPending, (<-received).Availability)

	terminalAt := time.Now().UTC()
	repository.changeSet.Revision = 4
	repository.changeSet.Availability = models.TurnChangeAvailabilityUnavailable
	repository.changeSet.Reason = models.TurnChangeReasonCaptureFailed
	repository.changeSet.TerminalAt = &terminalAt
	require.NoError(t, service.PublishTurnChangeSummary(ctx, "task-1", "session-1", "set-1"))

	settled := <-received
	require.EqualValues(t, 4, settled.Revision)
	require.Equal(t, models.TurnChangeAvailabilityUnavailable, settled.Availability)
	require.Equal(t, models.TurnChangeReasonCaptureFailed, settled.Reason)
	require.NotNil(t, settled.TerminalAt)
}
