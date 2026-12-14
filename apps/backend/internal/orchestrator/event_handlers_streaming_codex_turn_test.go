package orchestrator

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestPersistNativeCodexTurnIDLeavesCodexACPIdentityAbsent(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step1")
	session, err := repo.GetTaskSession(ctx, "s1")
	require.NoError(t, err)
	session.AgentProfileSnapshot = map[string]interface{}{
		"agent_id":   testCodexNativeAgentID,
		"agent_name": "codex-acp",
	}
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.config.CodexAppServerEnabled = true
	svc.turnService = &repoTurnService{repo: repo}
	turn, err := svc.turnService.StartTurn(ctx, "s1")
	require.NoError(t, err)

	svc.persistNativeCodexTurnID(ctx, &lifecycle.AgentStreamEventPayload{
		SessionID: "s1",
		Data:      &lifecycle.AgentStreamEventData{Type: streams.EventTypeTurnStarted, OperationID: "native-turn-1"},
	})

	stored, err := repo.GetTurn(ctx, turn.ID)
	require.NoError(t, err)
	require.NotContains(t, stored.Metadata, models.TurnMetaKeyCodexNativeTurnID)
}

func TestForkConversationUsesNativeTurnCapturedWithoutUsage(t *testing.T) {
	ctx := context.Background()
	manager := &forkTestAgentManager{mockAgentManager: &mockAgentManager{}, forkID: "fork-thread"}
	svc, repo, source := newForkTestService(t, manager, nil)
	svc.SetTurnService(&repoTurnService{repo: repo})

	turn, err := svc.turnService.StartTurn(ctx, source.ID)
	require.NoError(t, err)
	svc.persistNativeCodexTurnID(ctx, &lifecycle.AgentStreamEventPayload{
		SessionID: source.ID,
		Data:      &lifecycle.AgentStreamEventData{Type: streams.EventTypeTurnStarted, OperationID: "native-turn-regression"},
	})

	stored, err := repo.GetTurn(ctx, turn.ID)
	require.NoError(t, err)
	require.Equal(t, "native-turn-regression", stored.Metadata[models.TurnMetaKeyCodexNativeTurnID])

	require.NoError(t, svc.turnService.CompleteTurn(ctx, turn.ID))

	response, err := svc.ForkConversation(ctx, ForkConversationRequest{
		TaskID: source.TaskID, SourceSessionID: source.ID, TurnID: turn.ID, RequestID: uuid.NewString(),
	})
	require.NoError(t, err)
	require.Equal(t, source.TaskID, response.TaskID)
	require.Equal(t, source.ID, manager.forkSessionID)
	require.Equal(t, "native-turn-regression", manager.forkProviderTurn)

	stored, err = repo.GetTurn(ctx, turn.ID)
	require.NoError(t, err)
	require.Equal(t, codexAppServerAgentType, stored.Metadata["agent_type"])

	destination, err := repo.GetTaskSession(ctx, response.SessionID)
	require.NoError(t, err)
	require.Equal(t, source.TaskID, destination.TaskID)
}
