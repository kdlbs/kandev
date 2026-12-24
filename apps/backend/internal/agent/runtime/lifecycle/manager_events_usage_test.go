package lifecycle

import (
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/stretchr/testify/require"
)

func TestErrorEventPublishesPromptUsage(t *testing.T) {
	manager, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("exec-1", "task-1", "session-1")
	execution.promptGeneration = 7
	execution.promptTurnIDs = map[uint64]string{7: "failed-turn"}
	require.NoError(t, manager.executionStore.Add(execution))
	usage := &streams.PromptUsage{
		ProviderReportedCostCumulativeSubcents: 5000,
		ProviderReportedCostCumulativePresent:  true,
		CostCurrency:                           "USD",
		CounterMode:                            "cumulative",
	}
	publicationReleasedLifecycleLock := false
	eventBus.onPublish = func(published trackedEvent) {
		payload, ok := published.Event.Data.(AgentStreamEventPayload)
		if !ok || payload.Data == nil || payload.Data.Type != streams.EventTypePromptUsage {
			return
		}
		publicationReleasedLifecycleLock = execution.promptLifecycleMu.TryLock()
		if publicationReleasedLifecycleLock {
			execution.promptLifecycleMu.Unlock()
		}
	}

	manager.handleAgentEvent(execution, agentctl.AgentEvent{
		Type: streams.EventTypeError, SessionID: execution.SessionID,
		PromptGeneration: 7, Usage: usage,
	})

	var streamIndex, terminalIndex = -1, -1
	var promptUsage *AgentStreamEventPayload
	eventBus.mu.Lock()
	defer eventBus.mu.Unlock()
	for index, published := range eventBus.PublishedEvents {
		if published.Subject == events.BuildAgentStreamSubject(execution.SessionID) {
			payload, ok := published.Event.Data.(AgentStreamEventPayload)
			if ok && payload.Data != nil && payload.Data.Type == "prompt_usage" {
				streamIndex = index
				promptUsage = &payload
			}
		}
		if published.Subject == events.AgentFailed || published.Subject == events.AgentTurnFailed {
			terminalIndex = index
		}
	}
	require.NotNil(t, promptUsage, "failed usage must be published as an internal prompt_usage stream event")
	require.Equal(t, "failed-turn", promptUsage.Data.TurnID,
		"the event must retain the turn captured before error settlement")
	require.Equal(t, uint64(7), promptUsage.Data.PromptGeneration)
	require.Equal(t, usage, promptUsage.Data.Usage)
	require.True(t, publicationReleasedLifecycleLock,
		"synchronous usage stream publication must not hold the prompt lifecycle lock")
	require.GreaterOrEqual(t, terminalIndex, 0, "error settlement must publish a terminal lifecycle event")
	require.Less(t, streamIndex, terminalIndex, "usage publication must precede error settlement")
}
