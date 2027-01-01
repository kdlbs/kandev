package backendapp

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestMessageCreatorAdapterPersistsParentToolCallID(t *testing.T) {
	ctx := context.Background()
	harness := newBootStateTestHarness(t)
	require.NoError(t, harness.taskRepo.CreateWorkspace(ctx, &models.Workspace{
		ID: "ws-parent-metadata", Name: "Parent metadata",
	}))
	require.NoError(t, harness.taskRepo.CreateTask(ctx, &models.Task{
		ID: "task-parent-metadata", WorkspaceID: "ws-parent-metadata",
		Title: "Parent metadata", State: "todo",
	}))
	require.NoError(t, harness.taskRepo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-parent-metadata", TaskID: "task-parent-metadata",
		State: models.TaskSessionStateRunning,
	}))
	now := time.Now().UTC()
	require.NoError(t, harness.taskRepo.CreateTurn(ctx, &models.Turn{
		ID: "turn-parent-metadata", TaskSessionID: "session-parent-metadata",
		TaskID: "task-parent-metadata", StartedAt: now, CreatedAt: now, UpdatedAt: now,
	}))
	adapter := &messageCreatorAdapter{svc: harness.taskSvc}
	sessionID := "session-parent-metadata"
	taskID := "task-parent-metadata"
	turnID := "turn-parent-metadata"

	require.NoError(t, adapter.CreateAgentMessage(ctx, taskID, "root accumulated", sessionID, turnID, ""))
	require.NoError(t, adapter.CreateAgentMessage(ctx, taskID, "child accumulated", sessionID, turnID, "launch-child"))
	require.NoError(t, adapter.CreateAgentMessageStreaming(ctx, "child-stream-id", taskID, "child stream", sessionID, turnID, "launch-child"))
	require.NoError(t, adapter.CreateThinkingMessageStreaming(ctx, "child-thinking-id", taskID, "child thought", sessionID, turnID, "launch-child"))

	messages, err := harness.taskSvc.ListMessages(ctx, sessionID)
	require.NoError(t, err)
	byContent := make(map[string]*models.Message, len(messages))
	for _, message := range messages {
		byContent[message.Content] = message
	}
	root := byContent["root accumulated"]
	require.NotNil(t, root)
	require.NotContains(t, root.Metadata, "parent_tool_call_id")
	child := byContent["child accumulated"]
	require.NotNil(t, child)
	require.Equal(t, "launch-child", child.Metadata["parent_tool_call_id"])
	stream := byContent["child stream"]
	require.NotNil(t, stream)
	require.Equal(t, "launch-child", stream.Metadata["parent_tool_call_id"])

	thinking, err := harness.taskSvc.GetMessage(ctx, "child-thinking-id")
	require.NoError(t, err)
	require.Equal(t, "child thought", thinking.Metadata["thinking"])
	require.Equal(t, "launch-child", thinking.Metadata["parent_tool_call_id"])
}
