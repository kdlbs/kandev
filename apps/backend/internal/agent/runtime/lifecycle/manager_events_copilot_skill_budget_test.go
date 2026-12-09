package lifecycle

import (
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestCopilotSkillBudgetWarningDoesNotRecordActivity(t *testing.T) {
	for _, tc := range []struct {
		name             string
		promptGeneration uint64
	}{
		{name: "idle"},
		{name: "active turn", promptGeneration: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manager, eventBus := createTestManagerWithTracking()
			execution := createTestExecution("execution-copilot-skill-budget", "task-1", "session-1")
			execution.Status = v1.AgentStatusReady
			execution.promptGeneration = tc.promptGeneration
			execution.promptTurnIDs = map[uint64]string{4: "turn-origin"}
			if err := manager.executionStore.Add(execution); err != nil {
				t.Fatalf("add execution: %v", err)
			}

			manager.handleAgentEvent(execution, agentctl.AgentEvent{
				Type:             streams.EventTypeCopilotSkillBudgetWarning,
				PromptGeneration: tc.promptGeneration,
				TurnID:           "turn-origin",
				Text:             "leaked assistant text",
				Data: map[string]any{
					streams.AgentEventDataCopilotSkillBudgetWarningText: "4 of 4 skills exceeded the budget.",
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
			if len(events) != 1 || events[0].Data.Type != streams.EventTypeCopilotSkillBudgetWarning {
				t.Fatalf("published warning events = %+v", events)
			}
			if events[0].Data.PromptGeneration != 0 || events[0].Data.TurnID != "" ||
				events[0].Data.Text != "" || events[0].Data.DeliverySubmissionID != "" {
				t.Fatalf("warning carried turn or assistant identity: %+v", events[0].Data)
			}
		})
	}
}
