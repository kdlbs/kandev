package acp

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	acpsdk "github.com/coder/acp-go-sdk"
)

// TestClientAllowedExtensionNotifications proves the exact unprefixed Copilot
// method reaches the handler only when the connection opts in, using the real
// JSON-RPC reader rather than calling the callback directly.
func TestClientAllowedExtensionNotifications(t *testing.T) {
	const vendorMethod = "github.com/copilot/sessionEvent"

	clientToAgentReader, clientToAgentWriter := io.Pipe()
	agentToClientReader, agentToClientWriter := io.Pipe()
	t.Cleanup(func() {
		_ = clientToAgentReader.Close()
		_ = clientToAgentWriter.Close()
		_ = agentToClientReader.Close()
		_ = agentToClientWriter.Close()
	})

	got := make(chan string, 1)
	_ = NewClientSideConnectionWithLogger(
		NewClient(WithExtensionNotificationHandler(func(method string, _ json.RawMessage) {
			got <- method
		})),
		clientToAgentWriter,
		agentToClientReader,
		nil,
		acpsdk.WithAllowedExtensionNotifications(vendorMethod),
	)

	if err := writeJSONRPCLine(agentToClientWriter, map[string]any{
		"jsonrpc": "2.0",
		"method":  vendorMethod,
		"params":  map[string]any{"sessionId": "s-1", "type": "session.usage_info"},
	}); err != nil {
		t.Fatalf("write vendor notification: %v", err)
	}

	select {
	case method := <-got:
		if method != vendorMethod {
			t.Fatalf("handler method = %q, want %q", method, vendorMethod)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for allowed vendor notification")
	}
	_ = clientToAgentReader
}

// TestClientDefaultRejectsCopilotVendorNotification proves the same method is
// ignored without the explicit opt-in.
func TestClientDefaultRejectsCopilotVendorNotification(t *testing.T) {
	clientToAgentReader, clientToAgentWriter := io.Pipe()
	agentToClientReader, agentToClientWriter := io.Pipe()
	t.Cleanup(func() {
		_ = clientToAgentReader.Close()
		_ = clientToAgentWriter.Close()
		_ = agentToClientReader.Close()
		_ = agentToClientWriter.Close()
	})

	got := make(chan string, 1)
	barrier := make(chan struct{})
	_ = NewClientSideConnectionWithLogger(
		NewClient(WithExtensionNotificationHandler(func(method string, _ json.RawMessage) {
			if method == "_barrier" {
				close(barrier)
				return
			}
			got <- method
		})),
		clientToAgentWriter,
		agentToClientReader,
		nil,
	)

	if err := writeJSONRPCLine(agentToClientWriter, map[string]any{
		"jsonrpc": "2.0",
		"method":  "github.com/copilot/sessionEvent",
		"params":  map[string]any{"sessionId": "s-1", "type": "session.usage_info"},
	}); err != nil {
		t.Fatalf("write vendor notification: %v", err)
	}

	// This notification shares the SDK queue with extension notifications.
	if err := writeJSONRPCLine(agentToClientWriter, map[string]any{
		"jsonrpc": "2.0",
		"method":  "_barrier",
		"params":  map[string]any{},
	}); err != nil {
		t.Fatalf("write barrier notification: %v", err)
	}
	select {
	case <-barrier:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for notification barrier")
	}

	select {
	case method := <-got:
		t.Fatalf("unexpected handler dispatch for %q without opt-in", method)
	default:
	}
}

func TestAuthStatusNotificationDoesNotLogProtocolError(t *testing.T) {
	// The following extension notification is a barrier on the SDK notification queue.
	peer, send := io.Pipe()
	t.Cleanup(func() {
		_ = send.Close()
		_ = peer.Close()
	})
	barrier := make(chan struct{})
	client := NewClient(WithExtensionNotificationHandler(func(method string, _ json.RawMessage) {
		if method == "_barrier" {
			close(barrier)
		}
	}))
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelError}))
	_ = NewClientSideConnectionWithLogger(client, io.Discard, peer, logger)
	for _, method := range []string{"auth/status_update", "_barrier"} {
		if err := writeJSONRPCLine(send, map[string]any{"jsonrpc": "2.0", "method": method, "params": map[string]any{}}); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-barrier:
	case <-time.After(time.Second):
		t.Fatal("connection did not process the next notification")
	}
	if strings.Contains(logs.String(), "auth/status_update") {
		t.Fatalf("unexpected auth status error: %s", logs.String())
	}
}
