package orchestrator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestCancelAgent_BackgroundExitDoesNotStartForegroundTurn(t *testing.T) {
	ctx := t.Context()
	const (
		taskID      = "task1"
		sessionID   = "session1"
		executionID = "execution1"
		toolCallID  = "shell1"
	)
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	agentManager := &mockAgentManager{}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentManager)
	svc.turnService = &repoTurnService{repo: repo}
	svc.backgroundWorkObserver = &settlingBackgroundWorkObserver{open: []string{sessionID}}
	messages := &mockMessageCreator{}
	svc.messageCreator = messages
	svc.registerBackgroundWork(sessionID, toolCallID, executionID, toolCallID)
	require.True(t, svc.markForegroundIdle(sessionID))

	agentManager.cancelAgentFunc = func(ctx context.Context, sessionID string) error {
		// The detached shell can exit while the cancellation owner waits for the agent.
		payload := &lifecycle.AgentStreamEventPayload{
			TaskID:      taskID,
			SessionID:   sessionID,
			ExecutionID: executionID,
			Data: &lifecycle.AgentStreamEventData{
				Type:       agentEventToolUpdate,
				ToolCallID: toolCallID,
				ToolStatus: agentEventCompleted,
			},
		}
		svc.handleAgentStreamEvent(ctx, payload)
		payload.Data = &lifecycle.AgentStreamEventData{Type: streams.EventTypeBackgroundComplete}
		svc.handleAgentStreamEvent(ctx, payload)
		return nil
	}

	require.NoError(t, svc.CancelAgent(ctx, sessionID))
	require.Equal(t, int32(1), agentManager.cancelAgentCalls.Load())
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
	turnID, err := svc.peekActiveTurnID(ctx, sessionID)
	require.NoError(t, err)
	require.Empty(t, turnID)
	require.Len(t, messages.sessionMessages, 1)
	require.Equal(t, "Turn cancelled by user", messages.sessionMessages[0].content)
	require.Empty(t, messages.sessionMessages[0].turnID)
}
