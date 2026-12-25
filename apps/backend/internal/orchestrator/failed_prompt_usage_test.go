package orchestrator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
)

func TestFailedPromptUsageAttribution(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "")
	eventBus := &recordingEventBus{}
	service := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	service.eventBus = eventBus
	service.turnService = &repoTurnService{repo: repo}

	failedTurn, err := service.turnService.StartTurn(ctx, "s1")
	require.NoError(t, err)
	service.completeTurnForSession(ctx, "s1")
	successorTurn, err := service.turnService.StartTurn(ctx, "s1")
	require.NoError(t, err)
	service.markExecutionCompleted("s1", "exec-1")

	payload := &lifecycle.AgentStreamEventPayload{
		TaskID: "t1", SessionID: "s1", ExecutionID: "exec-1",
		Data: &lifecycle.AgentStreamEventData{
			Type: "prompt_usage", PromptGeneration: 9, TurnID: failedTurn.ID,
			Usage: &streams.PromptUsage{
				ProviderReportedCostCumulativeSubcents: 5000,
				ProviderReportedCostCumulativePresent:  true,
				CostCurrency:                           "USD",
				CounterKey:                             "opencode:verified-counter",
				CounterMode:                            "cumulative",
			},
		},
	}
	service.handleAgentStreamEvent(ctx, payload)
	service.handleAgentStreamEvent(ctx, payload)

	usageEvents := findAllPromptUsageEvents(t, eventBus, "s1")
	require.Len(t, usageEvents, 2, "replayed observations must preserve the same idempotency key")
	require.Equal(t, failedTurn.ID, usageEvents[0].TurnID)
	require.Equal(t, failedTurn.ID, usageEvents[1].TurnID)
	require.Equal(t, usageEvents[0].UsageEventID, usageEvents[1].UsageEventID)
	require.NotEqual(t, successorTurn.ID, usageEvents[0].TurnID,
		"late failed usage must not attach to the active successor")

	payload.Data.TurnID = ""
	service.handleAgentStreamEvent(ctx, payload)
	require.Len(t, findAllPromptUsageEvents(t, eventBus, "s1"), 2,
		"usage without captured turn identity must not fall back to the active turn")

	activeTurn, err := service.turnService.GetActiveTurn(ctx, "s1")
	require.NoError(t, err)
	require.Equal(t, successorTurn.ID, activeTurn.ID)
	for _, rec := range eventBus.events {
		require.Equal(t, events.BuildSessionPromptUsageSubject("s1"), rec.subject)
	}
}
