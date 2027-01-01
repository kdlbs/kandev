package codexappserver

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
)

func TestCodexReplyDisposition(t *testing.T) {
	tests := []struct {
		status string
		want   streams.ReplyDisposition
	}{
		{status: "completed", want: streams.ReplyDispositionCompleted},
		{status: "COMPLETED", want: streams.ReplyDispositionCompleted},
		{status: "failed", want: streams.ReplyDispositionExcluded},
		{status: "interrupted", want: streams.ReplyDispositionExcluded},
		{status: "cancelled", want: streams.ReplyDispositionExcluded},
		{status: "inProgress", want: streams.ReplyDispositionExcluded},
		{status: "", want: streams.ReplyDispositionExcluded},
	}
	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			if got := codexReplyDisposition(tt.status); got != tt.want {
				t.Fatalf("codexReplyDisposition(%q) = %q, want %q", tt.status, got, tt.want)
			}
		})
	}
}

func TestImmediateCompletedTurnStartPreservesReplyDisposition(t *testing.T) {
	server := newProtocolServer(t, func(req map[string]json.RawMessage, write func(any) error) error {
		method := readString(req, "method")
		id := req["id"]
		switch method {
		case "initialize":
			return write(resultFrame(id, map[string]any{"userAgent": "Codex CLI 0.154.0"}))
		case "initialized":
			return nil
		case "model/list":
			return write(resultFrame(id, map[string]any{"data": []any{}}))
		case "thread/start":
			return write(resultFrame(id, map[string]any{"thread": map[string]any{"id": "thread-1"}}))
		case "turn/start":
			return write(resultFrame(id, map[string]any{
				"turn": map[string]any{"id": "turn-1", "status": "completed"},
			}))
		default:
			return write(errorFrame(id, -32601, "unsupported"))
		}
	})
	defer server.close()

	adapter := NewAdapter(&shared.Config{WorkDir: "/workspace"}, logger.Default())
	defer func() { _ = adapter.Close() }()
	if err := adapter.Connect(server.clientWriter, server.clientReader); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := adapter.Initialize(ctx); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if _, err := adapter.NewSession(ctx, nil); err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	if err := adapter.Prompt(ctx, "hello", nil, 9); err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	deadline := time.After(3 * time.Second)
	for {
		select {
		case event := <-adapter.Updates():
			if event.Type != streams.EventTypeComplete {
				continue
			}
			if event.PromptGeneration != 9 || event.OperationID != "turn-1" {
				t.Fatalf("completion identity = %+v", event)
			}
			if event.ReplyDisposition != streams.ReplyDispositionCompleted {
				t.Fatalf("reply disposition = %q, want completed", event.ReplyDisposition)
			}
			return
		case <-deadline:
			t.Fatal("timed out waiting for immediate turn completion")
		}
	}
}

func TestInterruptedTurnNotificationHasNoInferredReply(t *testing.T) {
	server := newProtocolServer(t, func(req map[string]json.RawMessage, write func(any) error) error {
		method := readString(req, "method")
		id := req["id"]
		switch method {
		case "initialize":
			return write(resultFrame(id, map[string]any{"userAgent": "Codex CLI 0.154.0"}))
		case "initialized":
			return nil
		case "model/list":
			return write(resultFrame(id, map[string]any{"data": []any{}}))
		case "thread/start":
			return write(resultFrame(id, map[string]any{"thread": map[string]any{"id": "thread-1"}}))
		case "turn/start":
			if err := write(resultFrame(id, map[string]any{
				"turn": map[string]any{"id": "turn-1", "status": "inProgress"},
			})); err != nil {
				return err
			}
			go func() {
				time.Sleep(100 * time.Millisecond)
				_ = write(map[string]any{
					"jsonrpc": "2.0", "method": "turn/completed",
					"params": map[string]any{
						"threadId": "thread-1",
						"turn":     map[string]any{"id": "turn-1", "status": "interrupted"},
					},
				})
			}()
			return nil
		default:
			return write(errorFrame(id, -32601, "unsupported"))
		}
	})
	defer server.close()

	adapter := NewAdapter(&shared.Config{WorkDir: "/workspace"}, logger.Default())
	defer func() { _ = adapter.Close() }()
	if err := adapter.Connect(server.clientWriter, server.clientReader); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := adapter.Initialize(ctx); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if _, err := adapter.NewSession(ctx, nil); err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	if err := adapter.Prompt(ctx, "hello", nil, 4); err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	deadline := time.After(3 * time.Second)
	for {
		select {
		case event := <-adapter.Updates():
			if event.Type == streams.EventTypeError {
				t.Fatalf("interrupted turn without error text emitted an error event: %+v", event)
			}
			if event.Type != streams.EventTypeComplete {
				continue
			}
			if event.ReplyDisposition != streams.ReplyDispositionExcluded {
				t.Fatalf("reply disposition = %q, want excluded", event.ReplyDisposition)
			}
			return
		case <-deadline:
			t.Fatal("timed out waiting for interrupted completion")
		}
	}
}
