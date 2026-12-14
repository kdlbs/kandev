package backendapp

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

func TestTurnServiceAdapterCompleteTurnWithOutcomePersistsOutcome(t *testing.T) {
	ctx := context.Background()
	harness := newBootStateTestHarness(t)
	require.NoError(t, harness.taskRepo.CreateWorkspace(ctx, &taskmodels.Workspace{
		ID: "ws-turn-outcome-adapter", Name: "Turn outcome adapter",
	}))
	require.NoError(t, harness.taskRepo.CreateTask(ctx, &taskmodels.Task{
		ID: "task-turn-outcome-adapter", WorkspaceID: "ws-turn-outcome-adapter",
		Title: "Turn outcome adapter", State: "todo",
	}))
	require.NoError(t, harness.taskRepo.CreateTaskSession(ctx, &taskmodels.TaskSession{
		ID: "session-turn-outcome-adapter", TaskID: "task-turn-outcome-adapter",
		State: taskmodels.TaskSessionStateWaitingForInput,
	}))
	now := time.Now().UTC()
	turn := &taskmodels.Turn{
		ID: "turn-turn-outcome-adapter", TaskSessionID: "session-turn-outcome-adapter",
		TaskID: "task-turn-outcome-adapter", StartedAt: now, CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, harness.taskRepo.CreateTurn(ctx, turn))
	require.NoError(t, harness.taskRepo.CreateMessage(ctx, &taskmodels.Message{
		ID: "message-turn-outcome-adapter", TaskID: turn.TaskID, TaskSessionID: turn.TaskSessionID,
		TurnID: turn.ID, AuthorType: taskmodels.MessageAuthorUser, Type: taskmodels.MessageTypeMessage,
		Content: "/model Mock Smart",
	}))

	completed := make(chan *bus.Event, 1)
	subscription, err := harness.eventBus.Subscribe(events.TurnCompleted, func(_ context.Context, event *bus.Event) error {
		completed <- event
		return nil
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = subscription.Unsubscribe() })

	result := &streams.ConfigurationCommandResult{
		Status: "applied", ConfigID: "model", Requested: "Mock Smart", Effective: "Mock Smart", Confirmed: true,
	}
	adapter := newTurnServiceAdapter(harness.taskSvc)
	require.NoError(t, adapter.CompleteTurnWithOutcome(
		ctx, turn.ID, result, streams.ReplyDispositionCompleted,
	))

	stored, err := harness.taskRepo.GetTurn(ctx, turn.ID)
	require.NoError(t, err)
	require.Equal(t, "none", stored.Metadata[taskmodels.TurnMetaKeyReplyOutcome])
	require.NotNil(t, stored.CompletedAt)

	select {
	case event := <-completed:
		data, ok := event.Data.(map[string]interface{})
		require.True(t, ok, "turn.completed data has type %T", event.Data)
		require.Equal(t, result, data["configuration_result"])
		require.Equal(t, false, data["had_output"])
	case <-time.After(2 * time.Second):
		t.Fatal("turn.completed event was not published")
	}
}
