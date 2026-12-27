package orchestrator

import (
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestWakeupHoldBlockFailedNoticeIsIdempotent(t *testing.T) {
	const taskID = "task-wakeup-hold-block-failed"
	const sessionID = "session-wakeup-hold-block-failed"
	const revision = "hold-revision"

	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	service := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	service.messageCreator = newServiceBackedMessageCreator(repo)
	payload := &lifecycle.AgentStreamEventPayload{
		TaskID: taskID, SessionID: sessionID,
		Data: &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeWakeupHoldBlockFailed,
			Data: map[string]any{"revision": revision},
		},
	}

	service.handleWakeupHoldBlockFailed(t.Context(), payload, "execution-id")
	service.handleWakeupHoldBlockFailed(t.Context(), payload, "execution-id")

	messages, err := repo.ListMessages(t.Context(), sessionID)
	require.NoError(t, err)
	require.Len(t, messages, 1)
	require.Equal(t, models.MessageTypeStatus, messages[0].Type)
	require.Equal(t, wakeupHoldBlockFailedMessage, messages[0].Content)
	require.Equal(t, streams.EventTypeWakeupHoldBlockFailed, messages[0].Metadata["kind"])
	require.Equal(t, revision, messages[0].Metadata["revision"])
}
