package acp

import (
	"context"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// TestWaitForActiveToolCall_ReturnsOnContextCancel ensures a cancelled session
// breaks out of the poll loop immediately instead of blocking the handler
// until the timeout window expires.
func TestWaitForActiveToolCall_ReturnsOnContextCancel(t *testing.T) {
	a := newTestAdapter()
	ctx, cancel := context.WithCancel(t.Context())

	go func() {
		time.Sleep(5 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	tracked := a.waitForActiveToolCall(ctx, "tool-1", time.Second)
	elapsed := time.Since(start)

	if tracked {
		t.Fatalf("expected waitForActiveToolCall to return false on cancellation, got true")
	}
	if elapsed >= 200*time.Millisecond {
		t.Errorf("waitForActiveToolCall did not honor cancel: elapsed=%v", elapsed)
	}
}

// TestHandlePermissionRequest_NoDuplicateWhenToolCallNotificationLanded verifies
// the activeToolCalls check suppresses the synthetic tool_call emit when a
// SessionUpdate.ToolCall has already populated the map. Pre-existing guard;
// covered here so the race fix below has a baseline counterpart.
func TestHandlePermissionRequest_NoDuplicateWhenToolCallNotificationLanded(t *testing.T) {
	a := newTestAdapter()
	a.activeToolCalls["tool-1"] = &streams.NormalizedPayload{}

	_, _ = a.handlePermissionRequest(t.Context(), &PermissionRequest{
		SessionID:  "sess-1",
		ToolCallID: "tool-1",
		Title:      "Kandev: List Workspaces",
		ActionType: "other",
	})

	for _, ev := range drainEvents(a) {
		if ev.Type == streams.EventTypeToolCall {
			t.Fatalf("did not expect synthetic tool_call when notification already tracked, got %#v", ev)
		}
	}
}

// TestHandlePermissionRequest_WaitsForRacingToolCallNotification covers the
// race window: the SDK delivers a ToolCall SessionUpdate and a
// request_permission for the same toolCallID on separate goroutines, and the
// permission handler may run before the notification handler has populated
// activeToolCalls. Without the bounded wait, the handler would emit a
// synthetic tool_call that becomes a duplicate message in the chat.
func TestHandlePermissionRequest_WaitsForRacingToolCallNotification(t *testing.T) {
	a := newTestAdapter()

	go func() {
		time.Sleep(20 * time.Millisecond)
		a.mu.Lock()
		a.activeToolCalls["tool-1"] = &streams.NormalizedPayload{}
		a.mu.Unlock()
	}()

	_, _ = a.handlePermissionRequest(t.Context(), &PermissionRequest{
		SessionID:  "sess-1",
		ToolCallID: "tool-1",
		Title:      "Kandev: List Workspaces",
		ActionType: "other",
	})

	for _, ev := range drainEvents(a) {
		if ev.Type == streams.EventTypeToolCall {
			t.Fatalf("waited for racing tool_call notification but still emitted synthetic %#v", ev)
		}
	}
}

// TestHandlePermissionRequest_EmitsSyntheticAfterTimeout exercises the
// fallback path: when no ToolCall notification ever arrives, the bounded wait
// must give up and emit the synthetic tool_call so the UI still gets a row to
// attach the approval to. Agents that skip the ToolCall notification and go
// straight to request_permission rely on this path.
func TestHandlePermissionRequest_EmitsSyntheticAfterTimeout(t *testing.T) {
	a := newTestAdapter()

	start := time.Now()
	_, _ = a.handlePermissionRequest(t.Context(), &PermissionRequest{
		SessionID:  "sess-1",
		ToolCallID: "tool-1",
		Title:      "Kandev: List Workspaces",
		ActionType: "other",
	})
	elapsed := time.Since(start)

	if elapsed < syntheticToolCallRaceWindow {
		t.Errorf("handler returned before the race window expired: elapsed=%v window=%v", elapsed, syntheticToolCallRaceWindow)
	}

	var synthetic *AgentEvent
	for _, ev := range drainEvents(a) {
		if ev.Type == streams.EventTypeToolCall && ev.ToolCallID == "tool-1" {
			ev := ev
			synthetic = &ev
		}
	}
	if synthetic == nil {
		t.Fatalf("expected synthetic tool_call after timeout, got none")
	}
	if synthetic.ToolStatus != "pending_permission" {
		t.Errorf("synthetic ToolStatus = %q, want %q", synthetic.ToolStatus, "pending_permission")
	}
	if synthetic.ToolTitle != "Kandev: List Workspaces" {
		t.Errorf("synthetic ToolTitle = %q, want %q", synthetic.ToolTitle, "Kandev: List Workspaces")
	}
}

func TestHandlePermissionRequest_PreservesChildToolParent(t *testing.T) {
	cases := []struct {
		name       string
		meta       map[string]any
		wantParent string
	}{
		{
			name:       "child tool",
			meta:       map[string]any{"claudeCode": map[string]any{"parentToolUseId": "parent-tool"}},
			wantParent: "parent-tool",
		},
		{name: "top-level tool"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestAdapter()
			toolCall := a.convertToolCallUpdate("sess-1", &acp.SessionUpdateToolCall{
				ToolCallId: acp.ToolCallId("tool-1"), Title: "Run command", Meta: tc.meta,
			})
			if toolCall == nil {
				t.Fatal("tool call conversion returned nil")
			}
			var gotParent string
			a.SetPermissionHandler(func(_ context.Context, req *PermissionRequest) (*PermissionResponse, error) {
				gotParent = req.ParentToolCallID
				return &PermissionResponse{}, nil
			})

			_, err := a.handlePermissionRequest(t.Context(), &PermissionRequest{
				SessionID: "sess-1", ToolCallID: "tool-1", Title: "Run command",
			})
			if err != nil {
				t.Fatalf("handlePermissionRequest: %v", err)
			}
			if gotParent != tc.wantParent {
				t.Errorf("handler ParentToolCallID = %q, want %q", gotParent, tc.wantParent)
			}
		})
	}
}

func TestHandlePermissionRequest_UsesParentFromRequestMetadata(t *testing.T) {
	a := newTestAdapter()
	a.mu.Lock()
	a.activeToolCalls["child-tool"] = &streams.NormalizedPayload{}
	a.mu.Unlock()

	var gotParent string
	a.SetPermissionHandler(func(_ context.Context, req *PermissionRequest) (*PermissionResponse, error) {
		gotParent = req.ParentToolCallID
		return &PermissionResponse{}, nil
	})
	_, err := a.handlePermissionRequest(t.Context(), &PermissionRequest{
		SessionID: "sess-1", ToolCallID: "child-tool",
		ToolMeta: map[string]any{"claudeCode": map[string]any{"parentToolUseId": "parent-tool"}},
	})
	if err != nil {
		t.Fatalf("handlePermissionRequest: %v", err)
	}
	if gotParent != "parent-tool" {
		t.Fatalf("handler ParentToolCallID = %q, want parent-tool", gotParent)
	}
}

func TestPermissionRequestCarriesTheSubagentThatAsks(t *testing.T) {
	a := newTestAdapter()
	owners := map[string]string{}
	a.SetPermissionHandler(func(_ context.Context, req *PermissionRequest) (*PermissionResponse, error) {
		owners[req.ToolCallID] = req.ParentToolCallID
		return &PermissionResponse{Cancelled: true}, nil
	})
	a.activeToolCalls["child-tool"] = &streams.NormalizedPayload{}
	a.activeToolCalls["main-tool"] = &streams.NormalizedPayload{}
	a.trackToolCallLineage("child-tool", "agent-1")

	for _, call := range []string{"child-tool", "main-tool"} {
		if _, err := a.handlePermissionRequest(t.Context(), &PermissionRequest{SessionID: "sess-1", ToolCallID: call}); err != nil {
			t.Fatal(err)
		}
	}
	if owners["child-tool"] != "agent-1" || owners["main-tool"] != "" {
		t.Fatalf("owners = %#v", owners)
	}
}
