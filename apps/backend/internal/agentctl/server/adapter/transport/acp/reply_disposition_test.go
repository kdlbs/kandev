package acp

import (
	"context"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// fixedReplyAgent answers every prompt with one fixed terminal status and
// optional provider metadata. It is the transport-level fixture for reply
// disposition normalization.
type fixedReplyAgent struct {
	burstAgent
	stop acp.StopReason
	meta map[string]any
}

func (a *fixedReplyAgent) NewSession(context.Context, acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	return acp.NewSessionResponse{SessionId: "reply-disposition-session"}, nil
}

func (a *fixedReplyAgent) Prompt(context.Context, acp.PromptRequest) (acp.PromptResponse, error) {
	return acp.PromptResponse{StopReason: a.stop, Meta: a.meta}, nil
}

func TestReplyDisposition(t *testing.T) {
	mockFilterMeta := map[string]any{
		"kandevMock": map[string]any{"content_filtered": true},
	}
	tests := []struct {
		name    string
		agentID string
		stop    acp.StopReason
		meta    map[string]any
		want    streams.ReplyDisposition
	}{
		{
			name: "claude end turn is completed", agentID: claudeAgentID,
			stop: acp.StopReasonEndTurn, want: streams.ReplyDispositionCompleted,
		},
		{
			name: "codex end turn is completed", agentID: codexAgentID,
			stop: acp.StopReasonEndTurn, want: streams.ReplyDispositionCompleted,
		},
		{
			name: "copilot end turn is completed", agentID: copilotAgentID,
			stop: acp.StopReasonEndTurn, want: streams.ReplyDispositionCompleted,
		},
		{
			name: "mock end turn is completed", agentID: mockAgentID,
			stop: acp.StopReasonEndTurn, want: streams.ReplyDispositionCompleted,
		},
		{
			name: "unknown dialect end turn is completed", agentID: "custom-acp",
			stop: acp.StopReasonEndTurn, want: streams.ReplyDispositionCompleted,
		},
		{
			name: "unknown dialect ignores unrecognized metadata", agentID: "custom-acp",
			stop: acp.StopReasonEndTurn, meta: mockFilterMeta, want: streams.ReplyDispositionCompleted,
		},
		{
			name: "mock explicit structured filter", agentID: mockAgentID,
			stop: acp.StopReasonEndTurn, meta: mockFilterMeta, want: streams.ReplyDispositionContentFiltered,
		},
		{
			name: "mock false filter marker is ordinary", agentID: mockAgentID,
			stop: acp.StopReasonEndTurn,
			meta: map[string]any{"kandevMock": map[string]any{"content_filtered": false}},
			want: streams.ReplyDispositionCompleted,
		},
		{
			name: "cancellation is excluded", agentID: claudeAgentID,
			stop: acp.StopReasonCancelled, want: streams.ReplyDispositionExcluded,
		},
		{
			name: "refusal is excluded", agentID: claudeAgentID,
			stop: acp.StopReasonRefusal, want: streams.ReplyDispositionExcluded,
		},
		{
			name: "token limit is excluded", agentID: codexAgentID,
			stop: acp.StopReasonMaxTokens, want: streams.ReplyDispositionExcluded,
		},
		{
			name: "filter marker with a non-success stop is excluded", agentID: mockAgentID,
			stop: acp.StopReasonCancelled, meta: mockFilterMeta, want: streams.ReplyDispositionExcluded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fixedReplyAgent{stop: tt.stop, meta: tt.meta}
			a := newSingleAgentFixture(t, tt.agentID, fake, nil)
			drainEvents(a)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := a.Prompt(ctx, "hello", nil, 7); err != nil {
				t.Fatalf("Prompt: %v", err)
			}

			var complete *streams.AgentEvent
			for _, event := range drainEvents(a) {
				if event.Type == streams.EventTypeComplete {
					event := event
					complete = &event
				}
			}
			if complete == nil {
				t.Fatal("prompt did not emit a completion event")
			}
			if complete.PromptGeneration != 7 {
				t.Fatalf("prompt generation = %d, want 7", complete.PromptGeneration)
			}
			if complete.ReplyDisposition != tt.want {
				t.Fatalf("reply disposition = %q, want %q", complete.ReplyDisposition, tt.want)
			}
		})
	}
}
