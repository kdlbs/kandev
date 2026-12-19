package backendapp

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/clarification"
	mcporigin "github.com/kandev/kandev/internal/mcp/origin"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestCreateClarificationMessagesStampsTurnDeliveryOrigin(t *testing.T) {
	ctx := context.Background()
	harness := newBootStateTestHarness(t)
	require.NoError(t, harness.taskRepo.CreateWorkspace(ctx, &models.Workspace{
		ID: "ws-form-origin", Name: "Form origin",
	}))
	require.NoError(t, harness.taskRepo.CreateTask(ctx, &models.Task{
		ID: "task-form-origin", WorkspaceID: "ws-form-origin",
		Title: "Form origin", State: "todo",
	}))
	require.NoError(t, harness.taskRepo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "env-form-origin", TaskID: "task-form-origin", Status: models.TaskEnvironmentStatusReady,
		WorkspacePath: t.TempDir(),
	}))
	for _, sessionID := range []string{"session-form-origin", "session-form-unorigin"} {
		require.NoError(t, harness.taskRepo.CreateTaskSession(ctx, &models.TaskSession{
			ID: sessionID, TaskID: "task-form-origin", TaskEnvironmentID: "env-form-origin",
			State: models.TaskSessionStateRunning,
		}))
	}
	adapter := &messageCreatorAdapter{svc: harness.taskSvc}
	question := []clarification.Question{{ID: "q1", Prompt: "Continue?"}}

	originCtx := mcporigin.WithDeliveryOrigin(ctx, mcporigin.DeliveryOrigin{
		StreamID: "stream-form", Sequence: 14,
	})
	_, err := adapter.CreateClarificationRequestMessages(originCtx, "task-form-origin", "session-form-origin", "pending-origin", question, "")
	require.NoError(t, err)
	turn, err := harness.taskRepo.GetActiveTurnBySessionID(ctx, "session-form-origin")
	require.NoError(t, err)
	require.Equal(t, "stream-form", models.StringFromAny(turn.Metadata[models.TurnMetaKeyDeliveryStreamIDAtStart]))
	require.Equal(t, "14", models.StringFromAny(turn.Metadata[models.TurnMetaKeyDeliverySequenceAtStart]))

	_, err = adapter.CreateClarificationRequestMessages(ctx, "task-form-origin", "session-form-unorigin", "pending-unorigin", question, "")
	require.NoError(t, err)
	turn, err = harness.taskRepo.GetActiveTurnBySessionID(ctx, "session-form-unorigin")
	require.NoError(t, err)
	require.NotContains(t, turn.Metadata, models.TurnMetaKeyDeliveryStreamIDAtStart)
	require.NotContains(t, turn.Metadata, models.TurnMetaKeyDeliverySequenceAtStart)
}
