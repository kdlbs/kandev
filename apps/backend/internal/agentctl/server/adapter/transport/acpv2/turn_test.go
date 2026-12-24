package acpv2

import (
	"testing"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestForegroundOutcomeRequiresAcknowledgementAndTerminalState(t *testing.T) {
	for _, ackFirst := range []bool{true, false} {
		turn := &foregroundTurn{}
		if ackFirst {
			turn.acknowledge("prompt")
		}
		turn.observeState("running", "")
		turn.observeState("requires_action", "")
		if turn.settled() {
			t.Fatal("running or pending action does not settle the turn")
		}
		turn.observeState("idle", "cancelled")
		if !ackFirst && turn.settled() {
			t.Fatal("terminal state does not acknowledge insertion")
		}
		if !ackFirst {
			turn.acknowledge("prompt")
		}
		turn.observeState("idle", "end_turn")
		if !turn.settled() || turn.stopReason != "cancelled" {
			t.Fatalf("foreground turn did not retain its first terminal outcome: %+v", turn)
		}
	}
}

func TestForegroundIgnoresBaselineAndUnknownState(t *testing.T) {
	turn := &foregroundTurn{}
	turn.observeState("idle", "")
	turn.acknowledge("next-message")
	turn.observeState("unknown", "")
	if turn.settled() {
		t.Fatal("baseline idle or unknown state settled a foreground turn")
	}
	turn.observeState("running", "")
	turn.observeState("idle", "")
	if !turn.settled() || turn.stopReason != "" {
		t.Fatalf("idle transition without a stop reason lost its outcome: %+v", turn)
	}
}

func TestFinishTurnPublishesReplyDisposition(t *testing.T) {
	tests := []struct {
		name    string
		reason  string
		message string
		retain  bool
		want    streams.ReplyDisposition
	}{
		{name: "end turn is completed", reason: string(wire.StopReasonEndTurn), want: streams.ReplyDispositionCompleted},
		{name: "cancelled is excluded", reason: string(wire.StopReasonCancelled), want: streams.ReplyDispositionExcluded},
		{name: "refusal is excluded", reason: string(wire.StopReasonRefusal), want: streams.ReplyDispositionExcluded},
		{name: "max tokens is excluded", reason: string(wire.StopReasonMaxTokens), want: streams.ReplyDispositionExcluded},
		{name: "max turn requests is excluded", reason: string(wire.StopReasonMaxTurnRequests), want: streams.ReplyDispositionExcluded},
		{name: "error is excluded", reason: string(wire.StopReasonError), message: "failed", retain: true, want: streams.ReplyDispositionExcluded},
		{name: "unknown is excluded", reason: "unknown", message: "unknown", want: streams.ReplyDispositionExcluded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			turn := &promptTurn{generation: 3, submissionID: "submission-3"}
			turn.cancel = func() {}
			batch := &eventBatch{}
			finishTurn(turn, tt.reason, tt.message, nil, tt.retain, batch)
			if len(batch.events) != 1 {
				t.Fatalf("events = %d, want one terminal event", len(batch.events))
			}
			event := batch.events[0]
			if event.PromptGeneration != 3 || event.DeliverySubmissionID != "submission-3" {
				t.Fatalf("terminal identity = %+v", event)
			}
			if event.ReplyDisposition != tt.want {
				t.Fatalf("reply disposition = %q, want %q", event.ReplyDisposition, tt.want)
			}
		})
	}
}
