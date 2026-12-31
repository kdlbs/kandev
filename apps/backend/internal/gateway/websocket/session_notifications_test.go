package websocket

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/service"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestSessionNoticeSubscription(t *testing.T) {
	hub := newAccessTestHub(t)
	eventBus := bus.NewMemoryEventBus(testLogger())
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	RegisterSessionStreamNotifications(ctx, eventBus, hub, testLogger())
	client := registerAccessClient(t, hub, "notice-client", authn.Identity{UserID: "user-1", Role: authn.RoleMember})
	const sessionID = "notice-session"
	client.handleSessionSubscribe(&ws.Message{
		ID: "subscribe", Type: ws.MessageTypeRequest, Action: ws.ActionSessionSubscribe,
		Payload: []byte(`{"session_id":"notice-session"}`),
	})
	require.NoError(t, eventBus.Publish(ctx, events.BuildSessionNoticeSubject(sessionID),
		bus.NewEvent(events.SessionNoticeChanged, "test", map[string]any{
			"session_id": sessionID, "task_id": "notice-task",
			"notice": map[string]any{"key": "receipt:stream-1:1", "title": "Model fallback"},
		})))
	for {
		var raw outboundNotification
		select {
		case raw = <-client.send:
		case raw = <-client.controlSend:
		case <-ctx.Done():
			t.Fatal("session subscriber did not receive the notice")
		}
		var message ws.Message
		require.NoError(t, json.Unmarshal(raw.data, &message))
		if message.Action == ws.ActionSessionNoticeChanged && message.Type == ws.MessageTypeNotification {
			require.Contains(t, string(message.Payload), "Model fallback")
			return
		}
	}
}

func TestSessionStreamBroadcaster_FileChangeBatching(t *testing.T) {
	// Test that multiple file changes are batched correctly
	b := &SessionStreamBroadcaster{
		fileChangeBatch:  make(map[string][]any),
		fileChangeTimers: make(map[string]*time.Timer),
	}

	sessionID := "test-session-123"

	// Add multiple file changes
	for i := range 5 {
		b.fileChangeMu.Lock()
		b.fileChangeBatch[sessionID] = append(b.fileChangeBatch[sessionID], map[string]any{
			"path":       "/test/file" + string(rune('0'+i)) + ".txt",
			"operation":  "write",
			"session_id": sessionID,
		})
		b.fileChangeMu.Unlock()
	}

	// Check batch size
	b.fileChangeMu.Lock()
	batchLen := len(b.fileChangeBatch[sessionID])
	b.fileChangeMu.Unlock()

	if batchLen != 5 {
		t.Errorf("expected batch size 5, got %d", batchLen)
	}

	// Verify batch contents
	b.fileChangeMu.Lock()
	batch := b.fileChangeBatch[sessionID]
	for i, item := range batch {
		m, ok := item.(map[string]any)
		if !ok {
			t.Errorf("batch item %d is not a map", i)
			continue
		}
		if m["session_id"] != sessionID {
			t.Errorf("batch item %d has wrong session_id", i)
		}
	}
	b.fileChangeMu.Unlock()
}

func TestSessionStreamBroadcaster_MaxBatchSize(t *testing.T) {
	// Test that batch reaches max size correctly
	b := &SessionStreamBroadcaster{
		fileChangeBatch:  make(map[string][]any),
		fileChangeTimers: make(map[string]*time.Timer),
	}

	sessionID := "test-session-456"

	// Add maxFileChangeBatchSize items
	b.fileChangeMu.Lock()
	for range maxFileChangeBatchSize {
		b.fileChangeBatch[sessionID] = append(b.fileChangeBatch[sessionID], map[string]any{
			"path": "/test/file.txt",
		})
	}
	batchLen := len(b.fileChangeBatch[sessionID])
	b.fileChangeMu.Unlock()

	if batchLen != maxFileChangeBatchSize {
		t.Errorf("expected batch size %d, got %d", maxFileChangeBatchSize, batchLen)
	}

	// Verify the constant is set correctly
	if maxFileChangeBatchSize != 50 {
		t.Errorf("expected maxFileChangeBatchSize to be 50, got %d", maxFileChangeBatchSize)
	}
}

func TestSessionStreamBroadcaster_DebounceWindowConstant(t *testing.T) {
	// Verify debounce window is set to expected value
	expectedWindow := 100 * time.Millisecond
	if fileChangeDebounceWindow != expectedWindow {
		t.Errorf("expected fileChangeDebounceWindow to be %v, got %v", expectedWindow, fileChangeDebounceWindow)
	}
}

func TestSessionStreamBroadcaster_Close(t *testing.T) {
	b := &SessionStreamBroadcaster{
		fileChangeBatch:  make(map[string][]any),
		fileChangeTimers: make(map[string]*time.Timer),
	}

	// Add a timer
	sessionID := "test-session-789"
	b.fileChangeTimers[sessionID] = time.AfterFunc(time.Hour, func() {})
	b.fileChangeBatch[sessionID] = []any{map[string]any{"path": "/test.txt"}}

	// Close should clean up
	b.Close()

	if b.fileChangeBatch != nil {
		t.Error("expected fileChangeBatch to be nil after Close")
	}
	if b.fileChangeTimers != nil {
		t.Error("expected fileChangeTimers to be nil after Close")
	}
}

type hasGetSessionID struct {
	sessionID string
}

func (h hasGetSessionID) GetSessionID() string {
	return h.sessionID
}

func TestExtractSessionID(t *testing.T) {

	tests := []struct {
		name     string
		data     any
		expected string
	}{
		{
			name:     "nil data",
			data:     nil,
			expected: "",
		},
		{
			name:     "struct with GetSessionID",
			data:     hasGetSessionID{sessionID: "session-struct-123"},
			expected: "session-struct-123",
		},
		{
			name:     "pointer with GetSessionID",
			data:     &hasGetSessionID{sessionID: "session-ptr-123"},
			expected: "session-ptr-123",
		},
		{
			name: "map with session_id",
			data: map[string]any{
				"session_id": "session-123",
				"path":       "/test.txt",
			},
			expected: "session-123",
		},
		{
			name: "map without session_id",
			data: map[string]any{
				"path": "/test.txt",
			},
			expected: "",
		},
		{
			name:     "non-map type",
			data:     "string value",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractSessionID(tt.data)
			if result != tt.expected {
				t.Errorf("extractSessionID(%v) = %q, want %q", tt.data, result, tt.expected)
			}
		})
	}
}

// TestSessionStreamBroadcaster_SubscribesFallbackSubject pins the subject
// mapping: RegisterSessionStreamNotifications must subscribe the
// session_model_fallback wildcard so orchestrator publishes reach the hub.
func TestSessionStreamBroadcaster_SubscribesFallbackSubject(t *testing.T) {
	log := testLogger()
	eventBus := &subscriptionRecordingEventBus{MemoryEventBus: bus.NewMemoryEventBus(log)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	hub := NewHub(nil, log)
	b := RegisterSessionStreamNotifications(ctx, eventBus, hub, log)
	_ = b

	for _, subject := range eventBus.subjects {
		if subject == events.BuildSessionModelFallbackWildcardSubject() {
			return
		}
	}
	t.Fatalf("session stream broadcaster must subscribe the fallback wildcard subject %q",
		events.BuildSessionModelFallbackWildcardSubject())
}

// TestSessionStreamBroadcaster_BroadcastsFallbackNotification verifies a
// published session_model_fallback event is routed to the session's
// subscribers as the session.model_fallback action — the payload's
// GetSessionID must drive extractSessionID (a broken routing key drops the
// notification silently).
func TestSessionStreamBroadcaster_BroadcastsFallbackNotification(t *testing.T) {
	hub := newAccessTestHub(t)
	eventBus := bus.NewMemoryEventBus(testLogger())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_ = RegisterSessionStreamNotifications(ctx, eventBus, hub, testLogger())

	client := registerAccessClient(t, hub, "client-fallback", authn.Identity{UserID: "user-1", Role: authn.RoleMember})
	raw, err := json.Marshal(map[string]interface{}{"session_id": "session-fallback-1"})
	if err != nil {
		t.Fatalf("marshal subscribe payload: %v", err)
	}
	client.handleSessionSubscribe(&ws.Message{
		ID: "1", Type: ws.MessageTypeRequest, Action: ws.ActionSessionSubscribe, Payload: raw,
	})

	sessionID := "session-fallback-1"
	_ = eventBus.Publish(ctx, events.BuildSessionModelFallbackSubject(sessionID), bus.NewEvent(
		events.SessionModelFallbackUpdated,
		"test",
		lifecycle.SessionModelFallbackEventPayload{
			TaskID:        "task-1",
			SessionID:     sessionID,
			AgentID:       "a1",
			FallbackModel: "gpt-5",
			Timestamp:     time.Now().UTC().Format(time.RFC3339),
		},
	))

	// Wait deterministically on the client's send channels (the hub writes
	// the broadcast there synchronously) instead of polling on a clock.
	timeout := time.After(2 * time.Second)
	for {
		select {
		case raw := <-client.send:
			var msg ws.Message
			if err := json.Unmarshal(raw.data, &msg); err == nil && msg.Action == ws.ActionSessionModelFallback {
				return
			}
		case raw := <-client.controlSend:
			var msg ws.Message
			if err := json.Unmarshal(raw.data, &msg); err == nil && msg.Action == ws.ActionSessionModelFallback {
				return
			}
		case <-timeout:
			t.Fatalf("client did not receive %s", ws.ActionSessionModelFallback)
		}
	}
}

// TestSessionStreamBroadcaster_SubscribesLaunchWarningSubject verifies the
// session stream broadcaster subscribes the session.launch.warning wildcard
// subject task 05 publishes on. Without this the event never leaves the bus.
func TestSessionStreamBroadcaster_SubscribesLaunchWarningSubject(t *testing.T) {
	log := testLogger()
	eventBus := &subscriptionRecordingEventBus{MemoryEventBus: bus.NewMemoryEventBus(log)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	hub := NewHub(nil, log)
	b := RegisterSessionStreamNotifications(ctx, eventBus, hub, log)
	_ = b

	for _, subject := range eventBus.subjects {
		if subject == events.BuildSessionLaunchWarningWildcardSubject() {
			return
		}
	}
	t.Fatalf("session stream broadcaster must subscribe the launch warning wildcard subject %q",
		events.BuildSessionLaunchWarningWildcardSubject())
}

// TestSessionStreamBroadcaster_BroadcastsLaunchWarningNotification verifies a
// published session.launch.warning event is routed to the session's
// subscribers as the session.launch.warning action.
func TestSessionStreamBroadcaster_BroadcastsLaunchWarningNotification(t *testing.T) {
	hub := newAccessTestHub(t)
	eventBus := bus.NewMemoryEventBus(testLogger())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_ = RegisterSessionStreamNotifications(ctx, eventBus, hub, testLogger())

	client := registerAccessClient(t, hub, "client-launch-warning", authn.Identity{UserID: "user-1", Role: authn.RoleMember})
	raw, err := json.Marshal(map[string]interface{}{"session_id": "session-warn-1"})
	if err != nil {
		t.Fatalf("marshal subscribe payload: %v", err)
	}
	client.handleSessionSubscribe(&ws.Message{
		ID: "1", Type: ws.MessageTypeRequest, Action: ws.ActionSessionSubscribe, Payload: raw,
	})

	sessionID := "session-warn-1"
	_ = eventBus.Publish(ctx, events.BuildSessionLaunchWarningSubject(sessionID), bus.NewEvent(
		events.SessionLaunchWarning,
		"test",
		&lifecycle.LaunchWarningEventPayload{
			TaskID:     "task-1",
			SessionID:  sessionID,
			ExecutorID: "executor-1",
			Host:       "10.0.0.5",
			State:      "unreachable",
			Reason:     "timeout",
			Timestamp:  time.Now().UTC().Format(time.RFC3339),
		},
	))

	timeout := time.After(2 * time.Second)
	for {
		select {
		case raw := <-client.send:
			var msg ws.Message
			if err := json.Unmarshal(raw.data, &msg); err == nil && msg.Action == ws.ActionSessionLaunchWarning {
				return
			}
		case raw := <-client.controlSend:
			var msg ws.Message
			if err := json.Unmarshal(raw.data, &msg); err == nil && msg.Action == ws.ActionSessionLaunchWarning {
				return
			}
		case <-timeout:
			t.Fatalf("client did not receive %s", ws.ActionSessionLaunchWarning)
		}
	}
}

func TestSessionStreamBroadcaster_BroadcastsWorkspaceRecoveryToAllSessions(t *testing.T) {
	tests := []struct {
		name    string
		payload any
		marshal bool
	}{
		{
			name: "memory bus string slice",
			payload: map[string]any{
				"session_ids":  []string{"session-recovery-a", "session-recovery-b"},
				"operation_id": "operation-1",
			},
		},
		{
			name: "production event JSON round trip",
			payload: map[string]any{
				"session_ids":  []string{"session-recovery-a", "session-recovery-b"},
				"operation_id": "operation-1",
			},
			marshal: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hub := newAccessTestHub(t)
			eventBus := bus.NewMemoryEventBus(testLogger())
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			_ = RegisterSessionStreamNotifications(ctx, eventBus, hub, testLogger())

			clients := []*Client{
				registerAccessClient(t, hub, "client-recovery-a", authn.Identity{UserID: "user-1", Role: authn.RoleMember}),
				registerAccessClient(t, hub, "client-recovery-b", authn.Identity{UserID: "user-1", Role: authn.RoleMember}),
			}
			sessionIDs := []string{"session-recovery-a", "session-recovery-b"}
			for i, client := range clients {
				raw, err := json.Marshal(map[string]any{"session_id": sessionIDs[i]})
				if err != nil {
					t.Fatalf("marshal subscribe payload: %v", err)
				}
				client.handleSessionSubscribe(&ws.Message{
					ID: "1", Type: ws.MessageTypeRequest, Action: ws.ActionSessionSubscribe, Payload: raw,
				})
			}

			event := bus.NewEvent(events.SessionWorkspaceRecoveryChanged, "task-service", tt.payload)
			if tt.marshal {
				raw, err := json.Marshal(event)
				if err != nil {
					t.Fatalf("marshal production event: %v", err)
				}
				if err := json.Unmarshal(raw, event); err != nil {
					t.Fatalf("unmarshal production event: %v", err)
				}
				payload := event.Data.(map[string]any)
				if _, ok := payload["session_ids"].([]any); !ok {
					t.Fatalf("JSON event session_ids has type %T, want []any", payload["session_ids"])
				}
			}
			if err := eventBus.Publish(ctx, events.SessionWorkspaceRecoveryChanged, event); err != nil {
				t.Fatalf("publish recovery event: %v", err)
			}

			for _, client := range clients {
				assertClientReceivesAction(t, client, ws.ActionSessionWorkspaceRecoveryChanged)
			}
		})
	}
}

func assertClientReceivesAction(t *testing.T, client *Client, action string) {
	t.Helper()
	timeout := time.After(2 * time.Second)
	for {
		select {
		case raw := <-client.send:
			var msg ws.Message
			if err := json.Unmarshal(raw.data, &msg); err == nil && msg.Action == action {
				return
			}
		case raw := <-client.controlSend:
			var msg ws.Message
			if err := json.Unmarshal(raw.data, &msg); err == nil && msg.Action == action {
				return
			}
		case <-timeout:
			t.Fatalf("client did not receive %s", action)
		}
	}
}

func TestSessionStreamBroadcaster_SubscribesRuntimeStorageSubject(t *testing.T) {
	log := testLogger()
	eventBus := &subscriptionRecordingEventBus{MemoryEventBus: bus.NewMemoryEventBus(log)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	b := RegisterSessionStreamNotifications(ctx, eventBus, NewHub(nil, log), log)
	_ = b
	for _, subject := range eventBus.subjects {
		if subject == events.BuildSessionRuntimeStorageWildcardSubject() {
			return
		}
	}
	t.Fatalf("session stream broadcaster must subscribe the runtime storage wildcard subject %q",
		events.BuildSessionRuntimeStorageWildcardSubject())
}

func TestSessionStreamBroadcaster_BroadcastsRuntimeStorageNotification(t *testing.T) {
	hub := newAccessTestHub(t)
	eventBus := bus.NewMemoryEventBus(testLogger())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_ = RegisterSessionStreamNotifications(ctx, eventBus, hub, testLogger())

	client := registerAccessClient(t, hub, "client-storage", authn.Identity{UserID: "user-1", Role: authn.RoleMember})
	raw, err := json.Marshal(map[string]interface{}{"session_id": "session-storage-1"})
	if err != nil {
		t.Fatalf("marshal subscribe payload: %v", err)
	}
	client.handleSessionSubscribe(&ws.Message{
		ID: "1", Type: ws.MessageTypeRequest, Action: ws.ActionSessionSubscribe, Payload: raw,
	})

	sessionID := "session-storage-1"
	_ = eventBus.Publish(ctx, events.BuildSessionRuntimeStorageSubject(sessionID), bus.NewEvent(
		events.TaskSessionRuntimeStorageChanged,
		"test",
		lifecycle.RuntimeStorageObservation{
			TaskID: "task-1", SessionID: sessionID, State: "warning",
			Location: "local_runtime", Revision: 1, Epoch: 1,
		},
	))

	timeout := time.After(2 * time.Second)
	for {
		select {
		case raw := <-client.send:
			var msg ws.Message
			if err := json.Unmarshal(raw.data, &msg); err == nil && msg.Action == ws.ActionSessionRuntimeStorageChanged {
				return
			}
		case raw := <-client.controlSend:
			var msg ws.Message
			if err := json.Unmarshal(raw.data, &msg); err == nil && msg.Action == ws.ActionSessionRuntimeStorageChanged {
				return
			}
		case <-timeout:
			t.Fatalf("client did not receive %s", ws.ActionSessionRuntimeStorageChanged)
		}
	}
}

func TestRemoteContinuityRevision(t *testing.T) {
	hub := newAccessTestHub(t)
	eventBus := bus.NewMemoryEventBus(testLogger())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_ = RegisterSessionStreamNotifications(ctx, eventBus, hub, testLogger())

	sessionID := "session-recovery-revision"
	taskID := "task-recovery-revision"
	client := registerAccessClient(t, hub, "client-recovery", authn.Identity{UserID: "user-1", Role: authn.RoleMember})
	other := registerAccessClient(t, hub, "client-other", authn.Identity{UserID: "user-1", Role: authn.RoleMember})
	subscribePayload, err := json.Marshal(map[string]interface{}{"session_id": sessionID})
	require.NoError(t, err)
	client.handleSessionSubscribe(&ws.Message{
		ID: "1", Type: ws.MessageTypeRequest, Action: ws.ActionSessionSubscribe, Payload: subscribePayload,
	})
	otherPayload, err := json.Marshal(map[string]interface{}{"session_id": "session-other"})
	require.NoError(t, err)
	other.handleSessionSubscribe(&ws.Message{
		ID: "2", Type: ws.MessageTypeRequest, Action: ws.ActionSessionSubscribe, Payload: otherPayload,
	})

	require.NoError(t, eventBus.Publish(ctx, events.BuildSessionRecoverySummarySubject(sessionID), bus.NewEvent(
		events.TaskSessionRecoverySummaryChanged, "test", dto.RecoverySummaryDTO{
			TaskID: taskID, SessionID: sessionID, Generation: 2, Revision: 5,
			WorkspaceLifetime: "resource", OutputRecovery: "journaled",
			OfflineCancellation: "supported", Connection: "connected",
			HistoryIntegrity: "verified", TurnDisposition: "completed", SafeAction: "none",
		},
	)))

	timeout := time.After(2 * time.Second)
	for {
		select {
		case raw := <-client.send:
			var msg ws.Message
			if err := json.Unmarshal(raw.data, &msg); err != nil || msg.Action != ws.ActionSessionRecoverySummaryChanged {
				continue
			}
			var payload map[string]interface{}
			require.NoError(t, json.Unmarshal(msg.Payload, &payload))
			require.Equal(t, sessionID, payload["session_id"])
			require.Equal(t, taskID, payload["task_id"])
			require.Equal(t, float64(2), payload["generation"])
			require.Equal(t, float64(5), payload["revision"])
			require.Equal(t, "verified", payload["history_integrity"])
			select {
			case unexpected := <-other.send:
				t.Fatalf("foreign session subscriber received recovery notification: %s", string(unexpected.data))
			default:
			}
			return
		case raw := <-client.controlSend:
			var msg ws.Message
			if err := json.Unmarshal(raw.data, &msg); err != nil || msg.Action != ws.ActionSessionRecoverySummaryChanged {
				continue
			}
			return
		case <-timeout:
			t.Fatalf("client did not receive %s", ws.ActionSessionRecoverySummaryChanged)
		}
	}
}

func TestSubagentRunsNotificationRoutesOnlyToSessionSubscribers(t *testing.T) {
	hub := newAccessTestHub(t)
	eventBus := bus.NewMemoryEventBus(testLogger())
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = RegisterSessionStreamNotifications(ctx, eventBus, hub, testLogger())

	const (
		sessionID = "session-subagent-a"
		otherID   = "session-subagent-b"
	)
	subscriber := registerAccessClient(t, hub, "subagent-subscriber", authn.Identity{UserID: "user-1", Role: authn.RoleMember})
	other := registerAccessClient(t, hub, "subagent-other", authn.Identity{UserID: "user-1", Role: authn.RoleMember})
	subscribeClient := func(client *Client, id, sid string) {
		raw, err := json.Marshal(map[string]any{"session_id": sid})
		require.NoError(t, err)
		client.handleSessionSubscribe(&ws.Message{
			ID: id, Type: ws.MessageTypeRequest, Action: ws.ActionSessionSubscribe, Payload: raw,
		})
	}
	subscribeClient(subscriber, "1", sessionID)
	subscribeClient(other, "2", otherID)

	now := time.Now().UTC()
	update := service.SubagentRunUpdate{
		SessionID: sessionID,
		SubagentRunDTO: service.SubagentRunDTO{
			ToolCallID: "call-subagent-1",
			Title:      "Review auth changes",
			Model:      "claude-opus",
			ObservedAt: now,
			UpdatedAt:  now,
			HasDetails: true,
		},
	}
	require.NoError(t, eventBus.Publish(
		ctx,
		events.BuildSessionSubagentUpdatedSubject(sessionID),
		bus.NewEvent(events.SessionSubagentUpdated, "test", update),
	))

	timeout := time.After(2 * time.Second)
	for {
		select {
		case raw := <-subscriber.send:
			var message ws.Message
			require.NoError(t, json.Unmarshal(raw.data, &message))
			if message.Action != ws.ActionSessionSubagentUpdated {
				continue
			}
			require.Equal(t, ws.MessageTypeNotification, message.Type)
			var payload map[string]any
			require.NoError(t, json.Unmarshal(message.Payload, &payload))
			require.Equal(t, sessionID, payload["session_id"])
			require.Equal(t, "call-subagent-1", payload["tool_call_id"])
			require.Equal(t, "Review auth changes", payload["title"])
			require.Equal(t, "claude-opus", payload["model"])
			require.Equal(t, true, payload["has_details"])
			select {
			case raw := <-other.send:
				t.Fatalf("subscriber of another session received %s", string(raw.data))
			case raw := <-other.controlSend:
				var otherMessage ws.Message
				if err := json.Unmarshal(raw.data, &otherMessage); err == nil && otherMessage.Action == ws.ActionSessionSubagentUpdated {
					t.Fatalf("subscriber of another session received %s", string(raw.data))
				}
			default:
			}
			return
		case raw := <-subscriber.controlSend:
			var message ws.Message
			if err := json.Unmarshal(raw.data, &message); err == nil && message.Action == ws.ActionSessionSubagentUpdated {
				t.Fatal("expected notification, not a control response")
			}
		case <-timeout:
			t.Fatal("session subscriber did not receive session.subagent.updated")
		}
	}
}
