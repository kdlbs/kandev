package service

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestDismissTaskInterruptionPublishesCurrentProjection(t *testing.T) {
	ctx := context.Background()
	svc, eventBus, repo := createTestService(t)
	seedTurnErrorTask(t, ctx, repo, "task-interruption-dismiss", "ws-interruption-dismiss")
	const (
		interruptedAt = "2026-12-20T10:00:00Z"
		legacyAt      = "2026-12-19T10:00:00Z"
	)
	require.NoError(t, repo.SetTaskMetadataKey(ctx, "task-interruption-dismiss", models.MetaKeyInterruptedAt, interruptedAt))
	require.NoError(t, repo.SetTaskMetadataKey(ctx, "task-interruption-dismiss", models.MetaKeyInterruptedSessions, map[string]models.InterruptedSessionMarker{
		"session-a": {IncarnationID: "inc-a", InterruptedAt: interruptedAt, Token: "token-a"},
		"session-b": {IncarnationID: "inc-b", InterruptedAt: interruptedAt, Token: "token-b"},
	}))
	require.NoError(t, repo.SetTaskMetadataKey(ctx, "task-interruption-dismiss", models.MetaKeyLegacyInterruptedAt, legacyAt))
	require.NoError(t, repo.SetTaskMetadataKey(ctx, "task-interruption-dismiss", models.MetaKeyLastTurnError, models.TaskTurnError{
		StampValue: "error-stamp", SessionID: "session-error", TurnID: "turn", OccurredAt: time.Now().UTC(), Message: "failed",
	}))
	task, err := repo.GetTask(ctx, "task-interruption-dismiss")
	require.NoError(t, err)
	observedStamp := models.TaskInterruptionStamp(task.ID, task.Metadata)
	require.NotEmpty(t, observedStamp)

	require.NoError(t, repo.SetTaskMetadataKey(ctx, task.ID, models.MetaKeyInterruptedSessions, map[string]models.InterruptedSessionMarker{
		"session-a": {IncarnationID: "inc-a", InterruptedAt: interruptedAt, Token: "replacement-token"},
		"session-b": {IncarnationID: "inc-b", InterruptedAt: interruptedAt, Token: "token-b"},
	}))
	require.ErrorIs(t, svc.DismissTaskInterruption(ctx, task.ID, observedStamp), ErrTaskInterruptionStale)
	task, err = repo.GetTask(ctx, task.ID)
	require.NoError(t, err)
	freshStamp := models.TaskInterruptionStamp(task.ID, task.Metadata)
	require.NotEqual(t, observedStamp, freshStamp)
	current := latestTaskUpdateData(t, eventBus)
	require.Equal(t, true, current["interrupted"])
	require.Equal(t, freshStamp, current["interruption_stamp"])

	require.NoError(t, svc.DismissTaskInterruption(ctx, task.ID, freshStamp))
	task, err = repo.GetTask(ctx, task.ID)
	require.NoError(t, err)
	require.Empty(t, models.TaskInterruptionStamp(task.ID, task.Metadata))
	turnError, ok := models.LoadTaskTurnError(task.Metadata)
	require.True(t, ok)
	require.Equal(t, "error-stamp", turnError.StampValue)
	current = latestTaskUpdateData(t, eventBus)
	require.Equal(t, false, current["interrupted"])
	require.Equal(t, "", current["interruption_stamp"])
}

func TestDismissTaskInterruptionRequiresStamp(t *testing.T) {
	svc, _, _ := createTestService(t)
	require.ErrorIs(t, svc.DismissTaskInterruption(context.Background(), "task-1", ""), ErrTaskInterruptionStampRequired)
}

func TestDismissTaskInterruptionNotFoundPublishesCurrentProjection(t *testing.T) {
	ctx := context.Background()
	svc, eventBus, repo := createTestService(t)
	seedTurnErrorTask(t, ctx, repo, "task-interruption-not-found", "ws-interruption-not-found")

	require.ErrorIs(t, svc.DismissTaskInterruption(ctx, "task-interruption-not-found", "old-warning"), ErrTaskInterruptionNotFound)
	current := latestTaskUpdateData(t, eventBus)
	require.Equal(t, false, current["interrupted"])
	require.Equal(t, "", current["interruption_stamp"])
}

func latestTaskUpdateData(t *testing.T, eventBus *MockEventBus) map[string]interface{} {
	t.Helper()
	eventBus.mu.Lock()
	defer eventBus.mu.Unlock()
	require.NotEmpty(t, eventBus.publishedEvents)
	for i := len(eventBus.publishedEvents) - 1; i >= 0; i-- {
		event := eventBus.publishedEvents[i]
		if event == nil || event.Type != "task.updated" {
			continue
		}
		data, ok := event.Data.(map[string]interface{})
		require.True(t, ok)
		return data
	}
	t.Fatalf("no task.updated event found in %d published events", len(eventBus.publishedEvents))
	return nil
}
