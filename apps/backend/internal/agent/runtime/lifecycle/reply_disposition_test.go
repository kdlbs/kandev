package lifecycle

import (
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestReplyDispositionReachesReadyPayload(t *testing.T) {
	tests := []struct {
		name        string
		disposition streams.ReplyDisposition
		want        streams.ReplyDisposition
	}{
		{name: "completed", disposition: streams.ReplyDispositionCompleted, want: streams.ReplyDispositionCompleted},
		{name: "content filtered", disposition: streams.ReplyDispositionContentFiltered, want: streams.ReplyDispositionContentFiltered},
		{name: "excluded", disposition: streams.ReplyDispositionExcluded, want: streams.ReplyDispositionExcluded},
		{name: "absent", disposition: "", want: ""},
		{name: "malformed", disposition: "unexpected", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			execution := &AgentExecution{ID: "execution-1", Status: v1.AgentStatusRunning, promptGeneration: 7}
			event := &agentctl.AgentEvent{
				TurnID:           "turn-1",
				PromptGeneration: 7,
				ReplyDisposition: tt.disposition,
			}
			claim, ok := claimNumberedPromptCompletionState(execution, execution, event, false)
			if !ok {
				t.Fatal("completion was not claimed")
			}
			if claim.readyPayload.ReplyDisposition != tt.want {
				t.Fatalf("ready reply disposition = %q, want %q", claim.readyPayload.ReplyDisposition, tt.want)
			}
		})
	}
}

func TestReplyDispositionDoesNotCrossPromptGenerations(t *testing.T) {
	execution := &AgentExecution{ID: "execution-1", Status: v1.AgentStatusRunning, promptGeneration: 8}
	if _, ok := claimNumberedPromptCompletionState(execution, execution, &agentctl.AgentEvent{
		TurnID: "turn-new", PromptGeneration: 8, ReplyDisposition: streams.ReplyDispositionContentFiltered,
	}, false); !ok {
		t.Fatal("first completion was not claimed")
	}
	if _, ok := claimNumberedPromptCompletionState(execution, execution, &agentctl.AgentEvent{
		TurnID: "turn-old", PromptGeneration: 7, ReplyDisposition: streams.ReplyDispositionCompleted,
	}, false); ok {
		t.Fatal("stale generation supplied evidence for another prompt")
	}
}
