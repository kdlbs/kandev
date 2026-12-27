package acp

import (
	"encoding/json"
	"io"
	"reflect"
	"slices"
	"testing"
	"time"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const (
	cursorTodosFull    = `{"toolCallId":"t1","merge":false,"todos":[{"id":"a","content":"Alpha","status":"in_progress"},{"id":"b","content":"Beta","status":"pending"},{"id":"c","content":"Gamma","status":"pending"}]}`
	cursorTodosAdvance = `{"toolCallId":"t2","merge":true,"todos":[{"id":"a","content":"Alpha","status":"completed"},{"id":"b","content":"Beta","status":"in_progress"}]}`
	cursorTodosCancel  = `{"toolCallId":"t3","merge":true,"todos":[{"id":"c","content":"Gamma","status":"cancelled"}]}`
)

func newCursorTodosAdapter() *Adapter {
	a := newTestAdapterForAgent(cursorAgentID)
	a.sessionID = "session-1"
	return a
}

func requireCursorTodos(t *testing.T, a *Adapter, want ...streams.PlanEntry) {
	t.Helper()
	events := drainEvents(a)
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1 plan event: %+v", len(events), events)
	}
	if events[0].Type != streams.EventTypePlan || events[0].SessionID != "session-1" {
		t.Fatalf("event = %+v, want plan for session-1", events[0])
	}
	if !slices.Equal(events[0].PlanEntries, want) {
		t.Fatalf("entries = %+v, want %+v", events[0].PlanEntries, want)
	}
}

func TestCursorTodosFullAndPartialReports(t *testing.T) {
	a := newCursorTodosAdapter()

	a.handleCursorTodos(json.RawMessage(cursorTodosFull))
	requireCursorTodos(t, a,
		streams.PlanEntry{Description: "Alpha", Status: "in_progress"},
		streams.PlanEntry{Description: "Beta", Status: "pending"},
		streams.PlanEntry{Description: "Gamma", Status: "pending"})

	a.sweepCursorTaskMetaOnPromptEnd("session-1", 1)
	a.handleCursorTodos(json.RawMessage(cursorTodosAdvance))
	requireCursorTodos(t, a,
		streams.PlanEntry{Description: "Alpha", Status: "completed"},
		streams.PlanEntry{Description: "Beta", Status: "in_progress"},
		streams.PlanEntry{Description: "Gamma", Status: "pending"})

	a.handleCursorTodos(json.RawMessage(cursorTodosCancel))
	requireCursorTodos(t, a,
		streams.PlanEntry{Description: "Alpha", Status: "completed"},
		streams.PlanEntry{Description: "Beta", Status: "in_progress"},
		streams.PlanEntry{Description: "Gamma", Status: "cancelled"})

	a.handleCursorTodos(json.RawMessage(`{"merge":false,"todos":[{"id":"d","content":"Delta","status":"pending"}]}`))
	requireCursorTodos(t, a, streams.PlanEntry{Description: "Delta", Status: "pending"})
}

func TestCursorTodosUnusableReportsKeepTheList(t *testing.T) {
	a := newCursorTodosAdapter()
	a.handleCursorTodos(json.RawMessage(cursorTodosFull))
	drainEvents(a)

	for _, params := range []string{
		``, `not json`, `[]`, `null`, `{}`, `{"todos":null}`, `{"todos":"text"}`,
		`{"merge":true,"todos":[]}`,
		`{"merge":false,"todos":[null]}`,
		`{"merge":false,"todos":[{"content":"No ID","status":"pending"}]}`,
		`{"merge":false,"todos":[{"id":"x","status":"pending"}]}`,
		`{"merge":"true","todos":[{"id":"a","content":"Alpha","status":"completed"}]}`,
		`{"merge":null,"todos":[{"id":"a","content":"Alpha","status":"completed"}]}`,
		`{"merge":{},"todos":[{"id":"a","content":"Alpha","status":"completed"}]}`,
		`{"merge":true,"todos":[{"id":"a","content":"Alpha"}]}`,
		`{"merge":true,"todos":[{"id":"a","content":"Alpha","status":"done"}]}`,
		`{"merge":true,"todos":[{"id":"a","content":"Alpha","status":7}]}`,
		`{"merge":false,"todos":[{"id":"d","content":"Delta","status":"pending"},{"id":"x"}]}`,
	} {
		a.handleCursorTodos(json.RawMessage(params))
		if events := drainEvents(a); len(events) != 0 {
			t.Fatalf("params %q emitted %+v", params, events)
		}
	}

	a.handleCursorTodos(json.RawMessage(cursorTodosCancel))
	requireCursorTodos(t, a,
		streams.PlanEntry{Description: "Alpha", Status: "in_progress"},
		streams.PlanEntry{Description: "Beta", Status: "pending"},
		streams.PlanEntry{Description: "Gamma", Status: "cancelled"})
}

func TestCursorTodosEmptyFullReportClearsTheList(t *testing.T) {
	for _, clearing := range []string{`{"merge":false,"todos":[]}`, `{"todos":[]}`} {
		a := newCursorTodosAdapter()
		a.handleCursorTodos(json.RawMessage(cursorTodosFull))
		drainEvents(a)

		a.handleCursorTodos(json.RawMessage(clearing))
		requireCursorTodos(t, a, []streams.PlanEntry{}...)

		a.handleCursorTodos(json.RawMessage(cursorTodosCancel))
		requireCursorTodos(t, a, streams.PlanEntry{Description: "Gamma", Status: "cancelled"})
	}
}

func TestCursorTodosReplayIsBaselineForPartialReport(t *testing.T) {
	a := newCursorTodosAdapter()
	a.isLoadingSession, a.loadingSessionID = true, "session-1"
	replay := func(id string, todos ...any) {
		a.handleACPUpdate(makeNotification("session-1", acpsdk.SessionUpdate{ToolCall: &acpsdk.SessionUpdateToolCall{
			ToolCallId: acpsdk.ToolCallId(id), Kind: "other", Status: "pending",
			RawInput: map[string]any{"_toolName": "updateTodos", "todos": todos},
		}}), 0)
	}
	replay("replay-0-0",
		map[string]any{"id": "a", "content": "Alpha", "status": "TODO_STATUS_IN_PROGRESS"},
		map[string]any{"id": "b", "content": "Beta", "status": "TODO_STATUS_PENDING"})
	replay("replay-0-1", map[string]any{"id": "a", "content": "Alpha", "status": "TODO_STATUS_COMPLETED"})
	if events := drainEvents(a); len(events) != 0 {
		t.Fatalf("replay emitted %+v", events)
	}
	a.isLoadingSession, a.loadingSessionID = false, ""

	a.handleCursorTodos(json.RawMessage(`{"merge":true,"todos":[{"id":"b","content":"Beta","status":"in_progress"}]}`))
	requireCursorTodos(t, a,
		streams.PlanEntry{Description: "Alpha", Status: "completed"},
		streams.PlanEntry{Description: "Beta", Status: "in_progress"})
}

func TestCursorTodosResetDropsTheList(t *testing.T) {
	a := newCursorTodosAdapter()
	a.handleCursorTodos(json.RawMessage(cursorTodosFull))
	drainEvents(a)
	a.resetPendingSessionWork("session-1", "session-1")

	a.handleCursorTodos(json.RawMessage(cursorTodosCancel))
	requireCursorTodos(t, a, streams.PlanEntry{Description: "Gamma", Status: "cancelled"})
}

func TestCursorTodosRequestOverConnection(t *testing.T) {
	a := newTestAdapterForAgent(cursorAgentID)
	c2aR, c2aW := io.Pipe()
	a2cR, a2cW := io.Pipe()
	t.Cleanup(func() {
		_ = a.Close()
		_ = c2aR.Close()
		_ = c2aW.Close()
		_ = a2cR.Close()
		_ = a2cW.Close()
	})
	if err := a.Connect(c2aW, a2cR); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	acpsdk.NewAgentSideConnection(&initCaptureAgent{}, a2cW, c2aR)
	initializeTestAgent(t, a)
	a.mu.Lock()
	a.sessionID = "session-1"
	a.mu.Unlock()

	// The SDK refuses to send a non-underscore extension method, so write the
	// frame exactly as Cursor does.
	frame := `{"jsonrpc":"2.0","id":900,"method":"cursor/update_todos","params":` + cursorTodosCancel + "}\n"
	if _, err := io.WriteString(a2cW, frame); err != nil {
		t.Fatalf("write frame: %v", err)
	}
	select {
	case event := <-a.Updates():
		want := []streams.PlanEntry{{Description: "Gamma", Status: "cancelled"}}
		if event.Type != streams.EventTypePlan || !reflect.DeepEqual(event.PlanEntries, want) {
			t.Fatalf("event = %+v, want plan %+v", event, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no plan event for the vendor request")
	}
}
