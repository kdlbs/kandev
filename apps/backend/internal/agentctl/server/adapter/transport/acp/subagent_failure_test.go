package acp

import (
	"testing"

	sdk "github.com/coder/acp-go-sdk"
)

func TestFailedSubagentKeepsReportedReason(t *testing.T) {
	textBlocks := []any{map[string]any{"type": "text", "text": "Browser did not start"}}
	tests := []struct {
		name   string
		status sdk.ToolCallStatus
		output any
		want   string
	}{
		{"plain text", sdk.ToolCallStatusFailed, "Browser did not start", "Browser did not start"},
		{"text blocks", sdk.ToolCallStatusFailed, textBlocks, "Browser did not start"},
		{"no reason", sdk.ToolCallStatusFailed, nil, ""},
		{"completed output is not a reason", sdk.ToolCallStatusCompleted, "agentId: internal", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			adapter := newClaudeSubagentTestAdapter(t)
			meta := map[string]any{"claudeCode": map[string]any{"toolName": "Agent"}}
			adapter.convertToolCallUpdate("session-1", &sdk.SessionUpdateToolCall{
				ToolCallId: "task-1", Title: "Task", Status: sdk.ToolCallStatusPending, Meta: meta,
				RawInput: map[string]any{"description": "Run tests", "prompt": "Run them", "subagent_type": "Explore"},
			})
			status := tt.status
			event := adapter.convertToolCallResultUpdate("session-1", &sdk.SessionToolCallUpdate{
				ToolCallId: "task-1", Status: &status, RawOutput: tt.output, Meta: meta,
			})
			if event == nil || event.NormalizedPayload == nil {
				t.Fatal("expected a subagent update")
			}
			if got := event.NormalizedPayload.SubagentTask().ResultText; got != tt.want {
				t.Fatalf("ResultText = %q, want %q", got, tt.want)
			}
		})
	}
}
