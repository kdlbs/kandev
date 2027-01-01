package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

const (
	openCodeStoreMessage      = "Internal error: Failed to execute statement"
	openCodeStoreErrorKind    = "opencode.session_store_failure"
	openCodeStoreContinuation = "opencode_live_session_settled_tools_v1"
)

type storeFailureAgent struct {
	burstAgent
	conn          *sdk.AgentSideConnection
	notifications []sdk.SessionNotification
	promptErr     error
	mu            sync.Mutex
	promptCalls   int
}

func (a *storeFailureAgent) Initialize(_ context.Context, req sdk.InitializeRequest) (sdk.InitializeResponse, error) {
	return sdk.InitializeResponse{
		ProtocolVersion:   req.ProtocolVersion,
		AgentCapabilities: sdk.AgentCapabilities{LoadSession: true},
	}, nil
}

func (a *storeFailureAgent) NewSession(context.Context, sdk.NewSessionRequest) (sdk.NewSessionResponse, error) {
	return sdk.NewSessionResponse{SessionId: "store-session"}, nil
}

func (a *storeFailureAgent) Prompt(ctx context.Context, _ sdk.PromptRequest) (sdk.PromptResponse, error) {
	a.mu.Lock()
	a.promptCalls++
	first := a.promptCalls == 1
	a.mu.Unlock()
	if first {
		for _, notification := range a.notifications {
			if err := a.conn.SessionUpdate(ctx, notification); err != nil {
				return sdk.PromptResponse{}, err
			}
		}
		return sdk.PromptResponse{}, a.promptErr
	}
	return sdk.PromptResponse{StopReason: sdk.StopReasonEndTurn}, nil
}

func newStoreFailureFixture(t *testing.T, agentID string, fake *storeFailureAgent) *Adapter {
	t.Helper()
	a := newTestAdapterForAgent(agentID)
	c2aR, c2aW := io.Pipe()
	a2cR, a2cW := io.Pipe()
	require.NoError(t, a.Connect(c2aW, a2cR))
	fake.conn = sdk.NewAgentSideConnection(fake, a2cW, c2aR)
	t.Cleanup(func() {
		_ = a.Close()
		_ = c2aW.Close()
		_ = a2cW.Close()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, a.Initialize(ctx))
	_, err := a.NewSession(ctx, nil)
	require.NoError(t, err)
	return a
}

func openCodeStoreRequestError() *sdk.RequestError {
	return &sdk.RequestError{
		Code:    -32603,
		Message: openCodeStoreMessage,
		Data:    map[string]any{"errorName": "unknown", "service": "session"},
	}
}

func requestOpenCodeStorageContinuation(turn *promptTurnState) {
	turn.evidenceMu.Lock()
	turn.continuationSupportOverride = streams.ContinuationOpenCodeLiveSessionSettledTools
	turn.evidenceMu.Unlock()
}

func rawSessionNotification(t *testing.T, update map[string]any) sdk.SessionNotification {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"sessionId": "store-session", "update": update})
	require.NoError(t, err)
	var notification sdk.SessionNotification
	require.NoError(t, json.Unmarshal(raw, &notification))
	return notification
}

func toolCallNotification(t *testing.T, id, status, kind, title string, rawInput map[string]any) sdk.SessionNotification {
	t.Helper()
	update := map[string]any{
		"sessionUpdate": "tool_call",
		"toolCallId":    id,
		"title":         title,
		"kind":          kind,
		"status":        status,
	}
	if rawInput != nil {
		update["rawInput"] = rawInput
	}
	return rawSessionNotification(t, update)
}

func toolUpdateNotification(t *testing.T, id, status string) sdk.SessionNotification {
	t.Helper()
	return rawSessionNotification(t, map[string]any{
		"sessionUpdate": "tool_call_update",
		"toolCallId":    id,
		"status":        status,
	})
}

func promptAndWaitForError(t *testing.T, a *Adapter, prompt string, generation uint64) AgentEvent {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- a.Prompt(ctx, prompt, nil, generation) }()
	done := (<-chan error)(result)
	deadline := time.After(5 * time.Second)
	for {
		select {
		case event := <-a.updatesCh:
			if event.Type == streams.EventTypeError {
				return event
			}
		case err := <-done:
			done = nil
			if err != nil {
				t.Fatalf("prompt returned error instead of a terminal event: %v", err)
			}
		case <-deadline:
			t.Fatal("timed out waiting for the terminal error event")
		}
	}
}

func settledStoreToolNotifications(t *testing.T, count int) []sdk.SessionNotification {
	t.Helper()
	notifications := make([]sdk.SessionNotification, 0, count)
	for i := 0; i < count; i++ {
		notifications = append(notifications, toolCallNotification(t,
			fmt.Sprintf("settled-%d", i), "completed", "read", "Read fixture",
			map[string]any{"path": "fixture.txt"}))
	}
	return notifications
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.1
// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.3
func TestOpenCodeStorageFailureExactEnvelopeRetainsRuntimeWithSettledTools(t *testing.T) {
	notifications := settledStoreToolNotifications(t, 300)
	notifications = append(notifications,
		toolCallNotification(t, "failed-1", "failed", "execute", "Run test", nil))
	fake := &storeFailureAgent{notifications: notifications, promptErr: openCodeStoreRequestError()}
	a := newStoreFailureFixture(t, openCodeAgentID, fake)
	failure := promptAndWaitForError(t, a, "long turn", 7)
	require.Equal(t, streams.PromptFailureDispositionRetainRuntime, failure.PromptFailureDisposition)
	require.NotNil(t, failure.ProviderError)
	require.Equal(t, streams.ProviderErrorSourceACPPrompt, failure.ProviderError.Source)
	require.Equal(t, openCodeStoreErrorKind, failure.ProviderError.ErrorKind)
	require.Equal(t, -32603, failure.ProviderError.RPCCode)
	require.Equal(t, openCodeStoreMessage, failure.ProviderError.Message)
	raw, err := json.Marshal(failure.ProviderError)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "errorName")
	require.NotContains(t, string(raw), `"service"`)
	require.NotContains(t, string(raw), "database is locked")

	require.NotNil(t, failure.ContinuationSafety)
	require.Equal(t, streams.ContinuationSupport(openCodeStoreContinuation), failure.ContinuationSafety.Support)
	require.True(t, failure.ContinuationSafety.Known)
	require.False(t, failure.ContinuationSafety.Unsafe)
	require.False(t, failure.ContinuationSafety.Pending)
	require.True(t, failure.ContinuationSafety.SafeFor(7))
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.1
// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.8
func TestOpenCodeStorageFailureNearMatchesStayManual(t *testing.T) {
	for _, tc := range []struct {
		name    string
		agentID string
		code    int
		message string
		data    any
	}{
		{"wrong code", openCodeAgentID, -32602, openCodeStoreMessage, map[string]any{"errorName": "unknown", "service": "session"}},
		{"wrong message", openCodeAgentID, -32603, "Internal error", map[string]any{"errorName": "unknown", "service": "session"}},
		{"trailing period", openCodeAgentID, -32603, openCodeStoreMessage + ".", map[string]any{"errorName": "unknown", "service": "session"}},
		{"extra data field", openCodeAgentID, -32603, openCodeStoreMessage, map[string]any{"errorName": "unknown", "service": "session", "details": "SQLiteError"}},
		{"legacy mock details", openCodeAgentID, -32603, openCodeStoreMessage, map[string]any{"details": "SQLiteError: database is locked"}},
		{"wrong errorName", openCodeAgentID, -32603, openCodeStoreMessage, map[string]any{"errorName": "unknown2", "service": "session"}},
		{"wrong service", openCodeAgentID, -32603, openCodeStoreMessage, map[string]any{"errorName": "unknown", "service": "provider"}},
		{"missing service", openCodeAgentID, -32603, openCodeStoreMessage, map[string]any{"errorName": "unknown"}},
		{"data is not an object", openCodeAgentID, -32603, openCodeStoreMessage, "unknown"},
		{"data is nil", openCodeAgentID, -32603, openCodeStoreMessage, nil},
		{"other agent", claudeAgentID, -32603, openCodeStoreMessage, map[string]any{"errorName": "unknown", "service": "session"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &storeFailureAgent{promptErr: &sdk.RequestError{Code: tc.code, Message: tc.message, Data: tc.data}}
			a := newStoreFailureFixture(t, tc.agentID, fake)
			failure := promptAndWaitForError(t, a, "near match", 7)
			if failure.ProviderError != nil {
				require.Empty(t, failure.ProviderError.ErrorKind)
			}
			require.Nil(t, failure.ContinuationSafety)
		})
	}
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.4
func TestOpenCodeStorageFailureUnsettledWorkIsIneligible(t *testing.T) {
	permission := func(t *testing.T, status string) sdk.SessionNotification {
		t.Helper()
		return toolCallNotification(t, "tool-1", status, "execute", "Run command", nil)
	}
	for _, tc := range []struct {
		name          string
		notifications func(*testing.T) []sdk.SessionNotification
		wantSafe      bool
		wantPending   bool
		wantUnsafe    bool
	}{
		{
			name: "pending foreground tool",
			notifications: func(t *testing.T) []sdk.SessionNotification {
				return []sdk.SessionNotification{permission(t, "in_progress")}
			},
			wantPending: true,
		},
		{
			name: "failed tool update is settled",
			notifications: func(t *testing.T) []sdk.SessionNotification {
				return []sdk.SessionNotification{
					toolCallNotification(t, "tool-1", "in_progress", "execute", "Run command", nil),
					toolUpdateNotification(t, "tool-1", "failed"),
				}
			},
			wantSafe: true,
		},
		{
			name: "too many unsettled tool calls",
			notifications: func(t *testing.T) []sdk.SessionNotification {
				notifications := make([]sdk.SessionNotification, 0, continuationToolLimit+1)
				for i := 0; i <= continuationToolLimit; i++ {
					notifications = append(notifications, permission(t, "in_progress"))
					notifications[len(notifications)-1].Update.ToolCall.ToolCallId =
						sdk.ToolCallId(fmt.Sprintf("pending-%d", i))
				}
				return notifications
			},
			wantPending: true,
			wantUnsafe:  true,
		},
		{
			name: "unmatched update",
			notifications: func(t *testing.T) []sdk.SessionNotification {
				return []sdk.SessionNotification{toolUpdateNotification(t, "missing", "completed")}
			},
			wantUnsafe: true,
		},
		{
			name: "malformed status",
			notifications: func(t *testing.T) []sdk.SessionNotification {
				return []sdk.SessionNotification{toolCallNotification(t, "tool-1", "mystery", "execute", "Run command", nil)}
			},
			wantUnsafe: true,
		},
		{
			name: "background shell",
			notifications: func(t *testing.T) []sdk.SessionNotification {
				return []sdk.SessionNotification{toolCallNotification(t, "tool-1", "completed", "execute", "Background job",
					map[string]any{"command": "sleep 10", "background": true})}
			},
			wantUnsafe: true,
		},
		{
			name: "subagent call",
			notifications: func(t *testing.T) []sdk.SessionNotification {
				return []sdk.SessionNotification{toolCallNotification(t, "tool-1", "completed", "other", "subagent",
					map[string]any{"agent": "general", "description": "Inspect", "prompt": "Inspect fixture"})}
			},
			wantUnsafe: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &storeFailureAgent{notifications: tc.notifications(t), promptErr: openCodeStoreRequestError()}
			a := newStoreFailureFixture(t, openCodeAgentID, fake)
			failure := promptAndWaitForError(t, a, "turn", 7)
			require.NotNil(t, failure.ContinuationSafety)
			require.Equal(t, tc.wantSafe, failure.ContinuationSafety.SafeFor(7))
			require.Equal(t, tc.wantPending, failure.ContinuationSafety.Pending)
			require.Equal(t, tc.wantUnsafe, failure.ContinuationSafety.Unsafe)
		})
	}
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.4
func TestOpenCodeStorageFailureUnresolvedPermissionIsIneligible(t *testing.T) {
	a := newTestAdapterForAgent(openCodeAgentID)
	t.Cleanup(func() { _ = a.Close() })
	a.capabilities.LoadSession = true
	a.sessionID = "session-1"
	_, turn := a.registerPromptTurn(context.Background(), 7)
	t.Cleanup(func() { a.clearPromptTurn(turn) })
	a.handleACPUpdate(makeNotification("session-1", sdk.SessionUpdate{ToolCall: &sdk.SessionUpdateToolCall{
		ToolCallId: "tool-1", Title: "Run command", Kind: sdk.ToolKindExecute, Status: sdk.ToolCallStatusInProgress,
	}}), 7)
	options := []streams.PermissionOption{{OptionID: "allow", Kind: streams.PermissionOptionKindAllowOnce}}
	finish := a.beginContinuationPermission(turn, "session-1", "tool-1", options)
	require.NotNil(t, finish)
	completed := sdk.ToolCallStatusCompleted
	a.handleACPUpdate(makeNotification("session-1", sdk.SessionUpdate{ToolCallUpdate: &sdk.SessionToolCallUpdate{
		ToolCallId: "tool-1", Status: &completed,
	}}), 7)
	requestOpenCodeStorageContinuation(turn)
	snapshot := a.continuationSafetySnapshot(turn)
	require.True(t, snapshot.Pending, "the unresolved permission alone must keep the snapshot pending")
	require.False(t, snapshot.SafeFor(7))

	finish(&PermissionResponse{OptionID: "allow"}, nil)
	snapshot = a.continuationSafetySnapshot(turn)
	require.False(t, snapshot.Pending)
	require.True(t, snapshot.SafeFor(7))
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.3
func TestOpenCodeContinuationPermissionLimitCountsOnlyUnresolved(t *testing.T) {
	options := []streams.PermissionOption{{OptionID: "allow", Kind: streams.PermissionOptionKindAllowOnce}}
	newPermissionTurn := func(t *testing.T, support streams.ContinuationSupport) (*Adapter, *promptTurnState) {
		t.Helper()
		a := newTestAdapterForAgent(openCodeAgentID)
		t.Cleanup(func() { _ = a.Close() })
		a.dialect.continuationSupport = support
		a.capabilities.LoadSession = true
		a.sessionID = "session-1"
		_, turn := a.registerPromptTurn(context.Background(), 7)
		t.Cleanup(func() { a.clearPromptTurn(turn) })
		return a, turn
	}
	t.Run("opencode settled permissions do not consume the limit", func(t *testing.T) {
		a, turn := newPermissionTurn(t, streams.ContinuationOpenCodeLiveSessionSettledTools)
		for i := 0; i <= continuationToolLimit; i++ {
			finish := a.beginContinuationPermission(turn, "session-1", fmt.Sprintf("permission-%d", i), options)
			require.NotNil(t, finish, "permission %d", i+1)
			finish(&PermissionResponse{OptionID: "allow"}, nil)
		}
		require.False(t, turn.continuationUnsafe)
		require.Zero(t, turn.continuationPermissions)
	})
	t.Run("other support values keep the cumulative ID limit", func(t *testing.T) {
		a, turn := newPermissionTurn(t, streams.ContinuationNativeSavedHistoryV2)
		for i := 0; i < continuationToolLimit; i++ {
			finish := a.beginContinuationPermission(turn, "session-1", fmt.Sprintf("permission-%d", i), options)
			require.NotNil(t, finish)
			finish(&PermissionResponse{OptionID: "allow"}, nil)
		}
		require.Nil(t, a.beginContinuationPermission(turn, "session-1", "permission-overflow", options))
		require.True(t, turn.continuationUnsafe)
	})
	t.Run("duplicate tool permission IDs are rejected", func(t *testing.T) {
		a, turn := newPermissionTurn(t, streams.ContinuationOpenCodeLiveSessionSettledTools)
		finish := a.beginContinuationPermission(turn, "session-1", "permission-duplicate", options)
		require.NotNil(t, finish)
		finish(&PermissionResponse{OptionID: "allow"}, nil)
		require.Nil(t, a.beginContinuationPermission(turn, "session-1", "permission-duplicate", options))
		require.True(t, turn.continuationUnsafe)
		require.Zero(t, turn.continuationPermissions)
	})
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.8
func TestOpenCodeNonStorageFailuresPublishNoContinuationSafety(t *testing.T) {
	observed := append(settledStoreToolNotifications(t, 1),
		toolCallNotification(t, "failed-1", "failed", "execute", "Run test", nil))
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"peer disconnect", &sdk.RequestError{
			Code: -32603, Message: "peer disconnected before response",
			Data: map[string]any{"details": "transport closed"},
		}},
		{"generic internal error", &sdk.RequestError{
			Code: -32603, Message: "Internal error",
			Data: map[string]any{"details": "boom"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &storeFailureAgent{notifications: observed, promptErr: tc.err}
			a := newStoreFailureFixture(t, openCodeAgentID, fake)
			failure := promptAndWaitForError(t, a, "turn", 7)
			require.NotNil(t, failure.ProviderError)
			require.Nil(t, failure.ContinuationSafety)
		})
	}
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.8
func TestOpenCodeNativeRetryFailurePublishesNoContinuationSafety(t *testing.T) {
	t.Setenv(nativeRetryWaitEnv, "0s")
	a := newTestAdapterForAgent(openCodeAgentID)
	r1, w1 := io.Pipe()
	r2, w2 := io.Pipe()
	f := &nativeRetryAgent{
		done: make(chan struct{}), status: 429, kind: "provider.rate-limit", observedTools: true,
	}
	require.NoError(t, a.Connect(w1, r2))
	f.conn = sdk.NewAgentSideConnection(f, w2, r1)
	t.Cleanup(func() { _ = a.Close(); _ = w1.Close(); _ = w2.Close() })
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	require.NoError(t, a.Initialize(ctx))
	_, err := a.NewSession(ctx, nil)
	require.NoError(t, err)
	require.NoError(t, a.Prompt(ctx, "prompt", nil, 7))
	failure := waitForEventType(t, a, streams.EventTypeError)
	require.NotNil(t, failure.ProviderError)
	require.Equal(t, streams.ProviderErrorSourceNativeRetryExhausted, failure.ProviderError.Source)
	require.Nil(t, failure.ContinuationSafety)
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.3
func TestOpenCodeObservationStaysActiveForStorageSnapshot(t *testing.T) {
	a := newTestAdapterForAgent(openCodeAgentID)
	t.Cleanup(func() { _ = a.Close() })
	a.capabilities.LoadSession = true
	a.sessionID = "store-session"
	_, turn := a.registerPromptTurn(context.Background(), 7)
	t.Cleanup(func() { a.clearPromptTurn(turn) })
	for _, notification := range []sdk.SessionNotification{
		toolCallNotification(t, "read-1", "completed", "read", "Read fixture", map[string]any{"path": "fixture.txt"}),
		toolCallNotification(t, "failed-1", "failed", "execute", "Run test", nil),
		toolCallNotification(t, "permission-1", "in_progress", "execute", "Run command", nil),
	} {
		a.handleACPUpdate(notification, 7)
	}
	options := []streams.PermissionOption{{OptionID: "allow", Kind: streams.PermissionOptionKindAllowOnce}}
	finish := a.beginContinuationPermission(turn, "store-session", "permission-1", options)
	require.NotNil(t, finish)
	require.Len(t, turn.continuationTools, 3)
	require.Nil(t, a.continuationSafetySnapshot(turn), "non-storage turns must not emit OpenCode continuation evidence")
	finish(&PermissionResponse{OptionID: "allow"}, nil)
	a.handleACPUpdate(toolUpdateNotification(t, "permission-1", "completed"), 7)
	requestOpenCodeStorageContinuation(turn)
	snapshot := a.continuationSafetySnapshot(turn)
	require.NotNil(t, snapshot)
	require.Equal(t, streams.ContinuationOpenCodeLiveSessionSettledTools, snapshot.Support)
	require.False(t, snapshot.Pending)
	require.True(t, snapshot.SafeFor(7))
}

// @covers AC-PLATFORM-OPENCODE-STORE-RECOVERY-001.8
func TestGenericOpenCodePromptErrorKeepsGenericDiagnostic(t *testing.T) {
	fake := &storeFailureAgent{promptErr: &sdk.RequestError{
		Code: -32603, Message: openCodeStoreMessage,
		Data: map[string]any{"details": "SQLiteError: database is locked"},
	}}
	a := newStoreFailureFixture(t, openCodeAgentID, fake)
	failure := promptAndWaitForError(t, a, "turn", 7)
	require.NotNil(t, failure.ProviderError)
	require.Empty(t, failure.ProviderError.ErrorKind)
	require.Nil(t, failure.ContinuationSafety)
	require.NotContains(t, strings.ToLower(failure.Error), "database is locked")
}
