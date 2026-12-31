package api

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/journal"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestUnresolvedDeliveryResponseBlocksNewPrompts(t *testing.T) {
	msg := &ws.Message{ID: "request-1", Action: "agent.prompt"}
	capability := journal.StorageCapability{Durable: true, Unresolved: true}

	if response := unresolvedDeliveryResponse(msg, capability); response == nil {
		t.Fatal("new prompt must be blocked while durable delivery is unresolved")
	}
	capability.Unresolved = false
	if response := unresolvedDeliveryResponse(msg, capability); response != nil {
		t.Fatalf("resolved capability must allow prompts, got %v", response)
	}
}
