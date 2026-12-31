package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type streamPeer struct {
	server   *httptest.Server
	writes   chan []byte
	requests chan ws.Message
	done     chan struct{}
	once     sync.Once
	mu       sync.Mutex
	conns    []*websocket.Conn
}

func newStreamPeer(t *testing.T) *streamPeer {
	t.Helper()
	peer := &streamPeer{
		writes:   make(chan []byte, 16),
		requests: make(chan ws.Message, 16),
		done:     make(chan struct{}),
	}
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	peer.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		peer.mu.Lock()
		peer.conns = append(peer.conns, conn)
		peer.mu.Unlock()
		defer func() { _ = conn.Close() }()
		go func() {
			for {
				select {
				case data := <-peer.writes:
					if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
						return
					}
				case <-peer.done:
					return
				}
			}
		}()
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var msg ws.Message
			if err := json.Unmarshal(data, &msg); err != nil {
				continue
			}
			select {
			case peer.requests <- msg:
			case <-peer.done:
				return
			}
		}
	}))
	t.Cleanup(func() {
		peer.once.Do(func() { close(peer.done) })
		peer.mu.Lock()
		for _, conn := range peer.conns {
			_ = conn.Close()
		}
		peer.mu.Unlock()
		peer.server.Close()
	})
	return peer
}

func (p *streamPeer) send(t *testing.T, frame any) {
	t.Helper()
	data, err := json.Marshal(frame)
	if err != nil {
		t.Fatalf("marshal stream frame: %v", err)
	}
	select {
	case p.writes <- data:
	case <-time.After(time.Second):
		t.Fatal("timed out sending stream frame")
	}
}

func (p *streamPeer) nextRequest(t *testing.T) ws.Message {
	t.Helper()
	select {
	case msg := <-p.requests:
		return msg
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for a client stream request")
		return ws.Message{}
	}
}

func newLateReplyTestClient(
	t *testing.T,
	peer *streamPeer,
	log *logger.Logger,
	mcpHandler MCPHandler,
) (*Client, <-chan AgentEvent, <-chan error) {
	t.Helper()
	if log == nil {
		log = newTestLogger()
	}
	client := &Client{
		baseURL:         peer.server.URL,
		httpClient:      peer.server.Client(),
		logger:          log,
		pendingRequests: make(map[string]chan *ws.Message),
	}
	events := make(chan AgentEvent, 16)
	disconnects := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		client.Close()
	})
	if err := client.StreamUpdates(ctx, func(event AgentEvent) {
		events <- event
	}, mcpHandler, func(err error) {
		select {
		case disconnects <- err:
		default:
		}
	}); err != nil {
		t.Fatalf("StreamUpdates: %v", err)
	}
	return client, events, disconnects
}

func endStreamRequest(t *testing.T, peer *streamPeer, client *Client, action string) ws.Message {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := client.sendStreamRequest(ctx, action, map[string]any{"probe": "late-reply-secret"})
		result <- err
	}()
	request := peer.nextRequest(t)
	if request.Type != ws.MessageTypeRequest || request.Action != action {
		t.Fatalf("client frame = %+v, want %s request", request, action)
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("ended request error = %v, want context canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("request did not end after cancellation")
	}
	return request
}

func TestStreamUpdatesDiscardsLateReplies(t *testing.T) {
	peer := newStreamPeer(t)
	core, observed := observer.New(zapcore.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("create observed logger: %v", err)
	}
	client, events, disconnects := newLateReplyTestClient(t, peer, log, nil)

	first := endStreamRequest(t, peer, client, "agent.initialize")
	lateResponse, err := ws.NewResponse(first.ID, first.Action, map[string]any{
		"success":        true,
		"secret_payload": "late-response-secret",
	})
	if err != nil {
		t.Fatalf("build late response: %v", err)
	}
	peer.send(t, lateResponse)

	second := endStreamRequest(t, peer, client, "agent.prompt")
	lateError, err := ws.NewError(
		second.ID, second.Action, ws.ErrorCodeInternalError, "late-request-secret-error", nil,
	)
	if err != nil {
		t.Fatalf("build late error: %v", err)
	}
	peer.send(t, lateError)
	peer.send(t, AgentEvent{
		Type: streams.EventTypeMessageChunk, SessionID: "session-late", Text: "after late replies",
	})

	select {
	case event := <-events:
		if event.Type != streams.EventTypeMessageChunk || event.Text != "after late replies" {
			t.Fatalf("handler received %+v, want only the normal agent event", event)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("normal agent event was not delivered")
	}
	select {
	case event := <-events:
		t.Fatalf("handler received unexpected extra event %+v", event)
	case <-time.After(100 * time.Millisecond):
	}
	select {
	case err := <-disconnects:
		t.Fatalf("stream disconnected after late replies: %v", err)
	default:
	}
	if !client.HasAgentStream() {
		t.Fatal("stream stayed disconnected after late replies")
	}

	type discardedReply struct {
		id     string
		action string
	}
	discarded := map[string]discardedReply{}
	for _, entry := range observed.All() {
		if entry.Message != "discarding late agent stream reply" {
			continue
		}
		if entry.Level != zapcore.DebugLevel {
			t.Fatalf("discard log level = %s, want debug", entry.Level)
		}
		fields := entry.ContextMap()
		if len(fields) != 3 {
			t.Fatalf("discard log fields = %v, want only type, id and action", fields)
		}
		typ, _ := fields["type"].(string)
		id, _ := fields["id"].(string)
		action, _ := fields["action"].(string)
		discarded[typ] = discardedReply{id: id, action: action}
		if text := fmt.Sprint(entry.Message, fields); strings.Contains(text, "late-response-secret") ||
			strings.Contains(text, "late-request-secret-error") {
			t.Fatalf("discard log leaked reply payload: %s %v", entry.Message, fields)
		}
	}
	wantResponse := discardedReply{id: first.ID, action: first.Action}
	wantError := discardedReply{id: second.ID, action: second.Action}
	if discarded["response"] != wantResponse || discarded["error"] != wantError {
		t.Fatalf("discard logs = %v, want response %+v and error %+v", discarded, wantResponse, wantError)
	}
}

func TestStreamUpdatesKeepsAgentErrorEvents(t *testing.T) {
	peer := newStreamPeer(t)
	client, events, disconnects := newLateReplyTestClient(t, peer, nil, nil)
	peer.send(t, map[string]any{
		"type":       streams.EventTypeError,
		"session_id": "session-error",
		"error":      "agent error text",
	})

	select {
	case event := <-events:
		if event.Type != streams.EventTypeError || event.Error != "agent error text" {
			t.Fatalf("handler received %+v, want the agent error event", event)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agent error event without id was not delivered")
	}
	select {
	case err := <-disconnects:
		t.Fatalf("stream disconnected after agent error event: %v", err)
	default:
	}
	if !client.HasAgentStream() {
		t.Fatal("stream disconnected after agent error event")
	}
}

type recordingMCPHandler struct {
	requests chan ws.Message
}

func (h *recordingMCPHandler) Dispatch(_ context.Context, msg *ws.Message) (*ws.Message, error) {
	h.requests <- *msg
	return ws.NewResponse(msg.ID, msg.Action, map[string]any{"ok": true})
}

func TestStreamUpdatesDispatchesMCPRequestsWithIDs(t *testing.T) {
	peer := newStreamPeer(t)
	handler := &recordingMCPHandler{requests: make(chan ws.Message, 1)}
	client, events, disconnects := newLateReplyTestClient(t, peer, nil, handler)
	peer.send(t, ws.Message{
		ID:      "mcp-req-1",
		Type:    ws.MessageTypeRequest,
		Action:  "mcp.tools.call",
		Payload: json.RawMessage(`{"session_id":"session-mcp","pending_id":"pending-1"}`),
	})

	select {
	case request := <-handler.requests:
		if request.ID != "mcp-req-1" || request.Action != "mcp.tools.call" {
			t.Fatalf("MCP handler received %+v, want request id and action", request)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("MCP request with an id was discarded")
	}
	response := peer.nextRequest(t)
	if response.Type != ws.MessageTypeResponse || response.ID != "mcp-req-1" ||
		response.Action != "mcp.tools.call" {
		t.Fatalf("MCP response = %+v, want correlated response", response)
	}
	select {
	case event := <-events:
		t.Fatalf("MCP request reached the agent event handler: %+v", event)
	default:
	}
	select {
	case err := <-disconnects:
		t.Fatalf("stream disconnected after MCP request: %v", err)
	default:
	}
	if !client.HasAgentStream() {
		t.Fatal("stream disconnected after MCP request")
	}
}
