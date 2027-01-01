package codexappserver

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/common/logger"
)

// @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-003.3
func TestCancelWaitsForPendingTurnStart(t *testing.T) {
	received, interrupted := make(chan struct{}), make(chan string, 1)
	var started func() error
	server := newProtocolServer(t, func(request map[string]json.RawMessage, write func(any) error) error {
		id := request["id"]
		switch readString(request, "method") {
		case "initialize", "thread/start":
			return write(resultFrame(id, map[string]any{"thread": map[string]any{"id": "thread-1"}}))
		case "model/list":
			return write(resultFrame(id, map[string]any{"data": []any{}}))
		case "initialized":
			return nil
		case "turn/start":
			started = func() error {
				turn := map[string]any{"id": "turn-1", "status": "inProgress"}
				if err := write(map[string]any{"jsonrpc": "2.0", "method": "turn/started", "params": map[string]any{
					"threadId": "thread-1", "turn": turn,
				}}); err != nil {
					return err
				}
				return write(resultFrame(id, map[string]any{"turn": turn}))
			}
			close(received)
			return nil
		case "turn/interrupt":
			var params map[string]json.RawMessage
			_ = json.Unmarshal(request["params"], &params)
			interrupted <- readString(params, "turnId")
			return write(resultFrame(id, map[string]any{}))
		default:
			return write(errorFrame(id, -32601, "unsupported"))
		}
	})
	defer server.close()
	adapter := NewAdapter(&shared.Config{WorkDir: "/workspace"}, logger.Default())
	defer func() { _ = adapter.Close() }()
	require.NoError(t, adapter.Connect(server.clientWriter, server.clientReader))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, adapter.Initialize(ctx))
	_, err := adapter.NewSession(ctx, nil)
	require.NoError(t, err)
	require.NoError(t, adapter.Prompt(ctx, "hello", nil, 1))
	<-received

	cancelled := make(chan error, 1)
	go func() { cancelled <- adapter.Cancel(ctx) }()
	require.Never(t, func() bool { return len(cancelled) != 0 }, 100*time.Millisecond, 10*time.Millisecond,
		"the cancel gave up while the turn was starting")
	require.NoError(t, started())
	require.NoError(t, <-cancelled)
	require.Equal(t, "turn-1", <-interrupted)
}

// A cancel waiting on turn A's start must not interrupt turn B. The lock is held
// across A's resolution, A's end, and B's start, so the waiting cancel can only
// resume after B is active.
func TestCancelDoesNotInterruptSuccessorAfterRollover(t *testing.T) {
	received, interrupted := make(chan struct{}), make(chan string, 1)
	server := newProtocolServer(t, func(request map[string]json.RawMessage, write func(any) error) error {
		id := request["id"]
		switch readString(request, "method") {
		case "initialize", "thread/start":
			return write(resultFrame(id, map[string]any{"thread": map[string]any{"id": "thread-1"}}))
		case "model/list":
			return write(resultFrame(id, map[string]any{"data": []any{}}))
		case "initialized":
			return nil
		case "turn/start":
			close(received)
			return nil
		case "turn/interrupt":
			var params map[string]json.RawMessage
			_ = json.Unmarshal(request["params"], &params)
			interrupted <- readString(params, "turnId")
			return write(resultFrame(id, map[string]any{}))
		default:
			return write(errorFrame(id, -32601, "unsupported"))
		}
	})
	defer server.close()
	adapter := NewAdapter(&shared.Config{WorkDir: "/workspace"}, logger.Default())
	defer func() { _ = adapter.Close() }()
	require.NoError(t, adapter.Connect(server.clientWriter, server.clientReader))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, adapter.Initialize(ctx))
	_, err := adapter.NewSession(ctx, nil)
	require.NoError(t, err)
	require.NoError(t, adapter.Prompt(ctx, "first", nil, 1))
	<-received

	cancelled := make(chan error, 1)
	go func() { cancelled <- adapter.Cancel(ctx) }()
	require.Never(t, func() bool { return len(cancelled) != 0 }, 100*time.Millisecond, 10*time.Millisecond,
		"the cancel gave up while turn A was starting")

	adapter.mu.Lock()
	adapter.turnID = "turn-A"
	adapter.resolveTurnStartLocked()
	adapter.turnID = ""
	adapter.activeGeneration = 0
	adapter.turnSequence++
	adapter.activeGeneration = adapter.turnSequence
	adapter.promptPending = true
	adapter.turnStart = make(chan struct{})
	adapter.turnStartSeq++
	adapter.turnID = "turn-B"
	adapter.resolveTurnStartLocked()
	adapter.mu.Unlock()

	require.ErrorIs(t, <-cancelled, errTurnChangedBeforeInterrupt)
	select {
	case turn := <-interrupted:
		t.Fatalf("the cancel interrupted successor turn %q", turn)
	default:
	}
}
