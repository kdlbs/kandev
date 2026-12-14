package lifecycle

import (
	"testing"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

func TestCopilotManagedPluginsWarningDoesNotRecordActivity(t *testing.T) {
	for _, tc := range []struct {
		name             string
		promptGeneration uint64
	}{
		{name: "idle"},
		{name: "active turn", promptGeneration: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manager, eventBus := createTestManagerWithTracking()
			execution := createTestExecution("execution-copilot-plugins", "task-1", "session-1")
			execution.Status = v1.AgentStatusReady
			execution.promptGeneration = tc.promptGeneration
			execution.promptTurnIDs = map[uint64]string{4: "turn-origin"}
			if err := manager.executionStore.Add(execution); err != nil {
				t.Fatalf("add execution: %v", err)
			}

			manager.handleAgentEvent(execution, agentctl.AgentEvent{
				Type:             streams.EventTypeCopilotManagedPluginsWarning,
				PromptGeneration: tc.promptGeneration,
				TurnID:           "turn-origin",
				Text:             "Some plugins required by your organization admin could not be prepared.",
				Data: map[string]any{
					streams.AgentEventDataCopilotManagedPluginsWarning: streams.CopilotManagedPluginsWarningType,
				},
			})

			if execution.Status != v1.AgentStatusReady {
				t.Fatalf("execution status = %q, want the warning to leave activity unchanged", execution.Status)
			}
			if execution.messageBuffer.Len() != 0 || execution.assistantHistoryBuffer.Len() != 0 {
				t.Fatalf("warning entered assistant buffers: message=%q history=%q",
					execution.messageBuffer.String(), execution.assistantHistoryBuffer.String())
			}
			if execution.promptCompletionGeneration != 0 {
				t.Fatalf("prompt completion generation = %d, want no completion accounting",
					execution.promptCompletionGeneration)
			}
			events := eventBus.getStreamEvents()
			if len(events) != 1 || events[0].Data.Type != streams.EventTypeCopilotManagedPluginsWarning {
				t.Fatalf("published warning events = %+v", events)
			}
			if events[0].Data.PromptGeneration != 0 || events[0].Data.TurnID != "" || events[0].Data.Text != "" {
				t.Fatalf("warning carried turn or assistant identity: %+v", events[0].Data)
			}
		})
	}
}
