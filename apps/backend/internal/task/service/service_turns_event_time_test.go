package service

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestTurnUsesDeliveryEventTime(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	startEventTime := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	startCtx := models.WithTurnDeliveryOrigin(ctx, models.TurnDeliveryOrigin{
		StreamID: "event-time-stream", Sequence: 1, EventTime: startEventTime,
	})
	turn, err := svc.StartTurn(startCtx, sessionID)
	require.NoError(t, err)
	started, err := repo.GetTurn(ctx, turn.ID)
	require.NoError(t, err)
	require.True(t, started.StartedAt.Equal(startEventTime), "started_at = %v, want %v", started.StartedAt, startEventTime)
	require.True(t, started.CreatedAt.Equal(startEventTime), "created_at = %v, want %v", started.CreatedAt, startEventTime)
	require.True(t, started.UpdatedAt.After(startEventTime), "updated_at = %v, want current time", started.UpdatedAt)
	require.WithinDuration(t, time.Now().UTC(), started.UpdatedAt, time.Minute)

	completedAt := startEventTime.Add(2 * time.Minute)
	require.NoError(t, svc.CompleteTurn(models.WithDeliveryEventTime(ctx, completedAt), turn.ID))
	completed, err := repo.GetTurn(ctx, turn.ID)
	require.NoError(t, err)
	require.NotNil(t, completed.CompletedAt)
	require.True(t, completed.CompletedAt.Equal(completedAt), "completed_at = %v, want %v", completed.CompletedAt, completedAt)
	require.True(t, completed.StartedAt.Equal(startEventTime))
	require.True(t, completed.UpdatedAt.After(completedAt), "updated_at = %v, want current time", completed.UpdatedAt)
	require.WithinDuration(t, time.Now().UTC(), completed.UpdatedAt, time.Minute)

	secondStart := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	second, err := svc.StartTurn(models.WithTurnDeliveryOrigin(ctx, models.TurnDeliveryOrigin{
		StreamID: "event-time-stream", Sequence: 2, EventTime: secondStart,
	}), sessionID)
	require.NoError(t, err)
	earlyCompletion := secondStart.Add(-time.Hour)
	require.NoError(t, svc.CompleteTurn(models.WithDeliveryEventTime(ctx, earlyCompletion), second.ID))
	clamped, err := repo.GetTurn(ctx, second.ID)
	require.NoError(t, err)
	require.NotNil(t, clamped.CompletedAt)
	require.True(t, clamped.CompletedAt.Equal(secondStart),
		"completed_at = %v, must not be before started_at %v", clamped.CompletedAt, secondStart)
	require.WithinDuration(t, time.Now().UTC(), clamped.UpdatedAt, time.Minute)

	t.Run("user message keeps repository assigned time", func(t *testing.T) {
		oldEventTime := time.Now().UTC().Add(-3 * time.Hour)
		message, err := svc.CreateMessage(models.WithDeliveryEventTime(ctx, oldEventTime), &CreateMessageRequest{
			TaskSessionID: sessionID, TaskID: "task-123",
			Content: "user prompt", AuthorType: "user", Type: "message",
		})
		require.NoError(t, err)
		stored, err := repo.GetMessage(ctx, message.ID)
		require.NoError(t, err)
		require.True(t, stored.CreatedAt.After(oldEventTime.Add(time.Hour)),
			"user created_at = %v, want current time instead of event time %v", stored.CreatedAt, oldEventTime)
		require.WithinDuration(t, time.Now().UTC(), stored.CreatedAt, time.Minute)
	})
}

func TestSyntheticCompletedTurnUsesDeliveryEventTime(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	session, err := repo.GetTaskSession(ctx, setupTestSession(t, repo))
	require.NoError(t, err)
	producedAt := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)

	turn, err := svc.createCompletedTurn(models.WithDeliveryEventTime(ctx, producedAt), session)

	require.NoError(t, err)
	require.True(t, turn.StartedAt.Equal(producedAt), "started_at = %v", turn.StartedAt)
	require.NotNil(t, turn.CompletedAt)
	require.True(t, turn.CompletedAt.Equal(producedAt), "completed_at = %v", turn.CompletedAt)
	require.True(t, turn.UpdatedAt.After(producedAt))
}
