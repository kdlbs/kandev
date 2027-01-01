package acp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	sdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const cursorPromptStreamClosedMessage = "Cursor prompt stream closed: WritableIterable is closed"
const cursorPromptHTTP2ResetTestDetails = "[canceled] http/2 stream closed with error code CANCEL (0x8)"
const cursorPromptHTTP2ResetTestMessage = "Error: RetriableError: HTTP/2 stream closed with error code CANCEL (0x8)"

func TestCursorPromptHTTP2ResetContinuationEvidence(t *testing.T) {
	failure := sdk.NewInternalError(map[string]any{"details": cursorPromptHTTP2ResetTestDetails})
	events, err := runCursorPromptFailure(t, cursorAgentID, failure, true)
	if err != nil {
		t.Fatalf("Prompt returned an error: %v", err)
	}
	outputSeen := false
	for _, event := range events {
		if event.Type == streams.EventTypeMessageChunk && event.Text == "partial response" {
			outputSeen = true
		}
	}
	if !outputSeen {
		t.Fatalf("events = %+v, want streamed output before prompt failure", events)
	}
	promptFailure := cursorPromptFailureEvent(t, events)
	if promptFailure.ProviderError == nil ||
		promptFailure.ProviderError.Source != streams.ProviderErrorSourceCursorACP ||
		promptFailure.ProviderError.ProviderID != acpcompat.CursorAgentID ||
		promptFailure.ProviderError.Message != cursorPromptHTTP2ResetTestMessage {
		t.Fatalf("provider error = %+v, want the fixed HTTP/2 reset diagnostic", promptFailure.ProviderError)
	}
	if promptFailure.PromptFailureDisposition != streams.PromptFailureDispositionRetainRuntime {
		t.Fatalf("failure disposition = %q, want retain_runtime", promptFailure.PromptFailureDisposition)
	}
	if promptFailure.ContinuationSafety == nil || !promptFailure.ContinuationSafety.SafeFor(7) ||
		promptFailure.ContinuationSafety.CompletedTools != 1 {
		t.Fatalf("continuation evidence = %+v, want one completed safe tool for generation 7", promptFailure.ContinuationSafety)
	}
	encoded, err := json.Marshal(promptFailure)
	if err != nil {
		t.Fatalf("marshal prompt failure: %v", err)
	}
	if strings.Contains(string(encoded), "details") || strings.Contains(string(encoded), cursorPromptHTTP2ResetTestDetails) {
		t.Fatalf("raw request details crossed the event boundary: %s", encoded)
	}
	classified := routingerr.Classify(promptFailure.ProviderError.RoutingInput(
		routingerr.PhasePromptSend, cursorAgentID, promptFailure.Error,
	))
	if classified.Code != routingerr.CodeAgentTransportLost || classified.Confidence != routingerr.ConfHigh ||
		classified.ClassifierRule != "cursor.retriable_stream_reset.v1" {
		t.Fatalf("projected diagnostic classification = %+v, want high-confidence Cursor transport loss", classified)
	}
}

func TestCursorPromptHTTP2ResetNoOutputKeepsSafeEvidence(t *testing.T) {
	failure := sdk.NewInternalError(map[string]any{"details": cursorPromptHTTP2ResetTestDetails})
	events, err := runCursorPromptFailure(t, cursorAgentID, failure, false)
	if err != nil {
		t.Fatalf("Prompt returned an error: %v", err)
	}
	for _, event := range events {
		switch event.Type {
		case streams.EventTypeMessageChunk, streams.EventTypeReasoning,
			streams.EventTypeToolCall, streams.EventTypeToolUpdate:
			t.Fatalf("no-output prompt emitted activity: %+v", event)
		}
	}
	promptFailure := cursorPromptFailureEvent(t, events)
	if promptFailure.ContinuationSafety == nil || !promptFailure.ContinuationSafety.SafeFor(7) ||
		promptFailure.ContinuationSafety.CompletedTools != 0 || promptFailure.ContinuationSafety.Pending {
		t.Fatalf("continuation evidence = %+v, want safe empty evidence for generation 7", promptFailure.ContinuationSafety)
	}
}

func TestCursorPromptHTTP2ResetRejectsNearMatches(t *testing.T) {
	for _, tc := range []struct {
		name    string
		agentID string
		data    any
	}{
		{name: "different case", agentID: cursorAgentID, data: map[string]any{"details": "[Canceled] http/2 stream closed with error code CANCEL (0x8)"}},
		{name: "extra key", agentID: cursorAgentID, data: map[string]any{"details": cursorPromptHTTP2ResetTestDetails, "extra": true}},
		{name: "without canceled", agentID: cursorAgentID, data: map[string]any{"details": "http/2 stream closed with error code CANCEL (0x8)"}},
		{name: "context canceled", agentID: cursorAgentID, data: map[string]any{"details": "context canceled"}},
		{name: "deadline", agentID: cursorAgentID, data: map[string]any{"details": "context deadline exceeded"}},
		{name: "non-Cursor adapter", agentID: claudeAgentID, data: map[string]any{"details": cursorPromptHTTP2ResetTestDetails}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			events, err := runCursorPromptFailure(t, tc.agentID, sdk.NewInternalError(tc.data), false)
			if err != nil {
				t.Fatalf("Prompt returned an error: %v", err)
			}
			promptFailure := cursorPromptFailureEvent(t, events)
			if promptFailure.ProviderError == nil || promptFailure.ProviderError.Message != "Internal error" ||
				promptFailure.ContinuationSafety != nil {
				t.Fatalf("failure = %+v, want generic prompt error without continuation evidence", promptFailure)
			}
		})
	}
}

func TestCursorPromptHTTP2ResetLocalErrorStaysGeneric(t *testing.T) {
	local := sdk.NewInternalError(map[string]any{"details": cursorPromptHTTP2ResetTestDetails})
	if cursorPromptStreamClosed(local) {
		t.Fatal("local request error was treated as peer transport evidence")
	}
	a := newTestAdapter()
	a.agentID = cursorAgentID
	t.Cleanup(func() { _ = a.Close() })
	if _, ok := a.retainedACPApplicationError(local); ok {
		t.Fatal("local request error produced a retained provider failure")
	}
	if a.sendCursorPromptStreamClosedFailure(
		"session", 7, nil, streams.PromptFailureDispositionRetainRuntime, local, "", nil,
	) {
		t.Fatal("local request error produced Cursor continuation evidence")
	}
}

func TestCursorPromptHTTP2ResetTraceRedactsKnownReplies(t *testing.T) {
	a := &Adapter{agentID: cursorAgentID}
	for _, tc := range []struct {
		name    string
		details string
	}{
		{name: "stream closed", details: "WritableIterable is closed"},
		{name: "HTTP/2 reset", details: cursorPromptHTTP2ResetTestDetails},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := remoteACPRequestError(t, -32603, "Internal error", map[string]any{"details": tc.details})
			traced := a.promptErrorForTrace(err)
			if traced.Error() != "cursor prompt stream closed" || strings.Contains(traced.Error(), tc.details) {
				t.Fatalf("trace error = %q, want redacted Cursor diagnostic", traced)
			}
		})
	}
}

func cursorPromptFailureEvent(t *testing.T, events []AgentEvent) *AgentEvent {
	t.Helper()
	var promptFailure *AgentEvent
	for i := range events {
		if events[i].Type != streams.EventTypeError {
			continue
		}
		if promptFailure != nil {
			t.Fatal("received more than one prompt error event")
		}
		promptFailure = &events[i]
	}
	if promptFailure == nil {
		t.Fatalf("events = %+v, want one prompt error", events)
	}
	return promptFailure
}

func TestCursorPromptStreamClosedContinuationEvidence(t *testing.T) {
	failure := sdk.NewInternalError(map[string]any{"details": "WritableIterable is closed"})
	events, err := runCursorPromptFailure(t, cursorAgentID, failure, true)
	if err != nil {
		t.Fatalf("Prompt returned an error: %v", err)
	}

	var promptFailure *AgentEvent
	messageIndex := -1
	failureIndex := -1
	for i := range events {
		if events[i].Type == streams.EventTypeMessageChunk && events[i].Text == "partial response" {
			messageIndex = i
		}
		if events[i].Type == streams.EventTypeError {
			if promptFailure != nil {
				t.Fatal("received more than one prompt error event")
			}
			promptFailure = &events[i]
			failureIndex = i
		}
	}
	if promptFailure == nil {
		t.Fatalf("events = %+v, want one prompt error", events)
	}
	if messageIndex < 0 || messageIndex >= failureIndex {
		t.Fatalf("events = %+v, want the streamed response before the prompt error", events)
	}
	if promptFailure.ProviderError == nil ||
		promptFailure.ProviderError.Source != streams.ProviderErrorSourceCursorACP ||
		promptFailure.ProviderError.ProviderID != acpcompat.CursorAgentID ||
		promptFailure.ProviderError.Message != cursorPromptStreamClosedMessage {
		t.Fatalf("provider error = %+v, want the fixed Cursor diagnostic", promptFailure.ProviderError)
	}
	if promptFailure.ProviderError.OccurredAt.IsZero() {
		t.Fatal("provider error timestamp is empty")
	}
	if promptFailure.PromptFailureDisposition != streams.PromptFailureDispositionRetainRuntime {
		t.Fatalf("failure disposition = %q, want retain_runtime", promptFailure.PromptFailureDisposition)
	}
	if promptFailure.ContinuationSafety == nil || !promptFailure.ContinuationSafety.SafeFor(7) ||
		promptFailure.ContinuationSafety.CompletedTools != 1 {
		t.Fatalf("continuation evidence = %+v, want one completed safe tool for generation 7", promptFailure.ContinuationSafety)
	}
	encoded, err := json.Marshal(promptFailure)
	if err != nil {
		t.Fatalf("marshal prompt failure: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("decode prompt failure: %v", err)
	}
	if _, ok := fields["data"]; ok {
		t.Fatalf("raw request data crossed the event boundary: %s", encoded)
	}
	if strings.Contains(string(encoded), `"details"`) {
		t.Fatalf("raw request details crossed the event boundary: %s", encoded)
	}
}

func TestCursorPromptStreamClosedNoOutputKeepsReplayEvidence(t *testing.T) {
	failure := sdk.NewInternalError(map[string]any{"details": "WritableIterable is closed"})
	events, err := runCursorPromptFailure(t, cursorAgentID, failure, false)
	if err != nil {
		t.Fatalf("Prompt returned an error: %v", err)
	}

	var promptFailure *AgentEvent
	for i := range events {
		switch events[i].Type {
		case streams.EventTypeMessageChunk, streams.EventTypeReasoning, streams.EventTypeToolCall,
			streams.EventTypeToolUpdate, streams.EventTypeShellOutputUpdate, streams.EventTypePlan,
			streams.EventTypeAgentPlan, streams.EventTypeBackgroundComplete, streams.EventTypePermissionRequest:
			t.Fatalf("no-output prompt emitted activity: %+v", events[i])
		case streams.EventTypeError:
			if promptFailure != nil {
				t.Fatal("received more than one prompt error event")
			}
			promptFailure = &events[i]
		}
	}
	if promptFailure == nil {
		t.Fatalf("events = %+v, want one prompt error", events)
	}
	if promptFailure.ContinuationSafety == nil || !promptFailure.ContinuationSafety.SafeFor(7) ||
		promptFailure.ContinuationSafety.CompletedTools != 0 || promptFailure.ContinuationSafety.Pending {
		t.Fatalf("continuation evidence = %+v, want safe empty evidence for generation 7", promptFailure.ContinuationSafety)
	}
}

func TestCursorPromptStreamClosedRejectsOtherShapes(t *testing.T) {
	var nullData any
	if err := json.Unmarshal([]byte("null"), &nullData); err != nil {
		t.Fatalf("decode null request data: %v", err)
	}
	for _, tc := range []struct {
		name    string
		agentID string
		message string
		failure error
	}{
		{name: "bare code", agentID: cursorAgentID, message: "Internal error", failure: sdk.NewInternalError(nil)},
		{name: "null data", agentID: cursorAgentID, message: "Internal error", failure: &sdk.RequestError{Code: -32603, Message: "Internal error", Data: nullData}},
		{name: "extra field", agentID: cursorAgentID, message: "Internal error", failure: sdk.NewInternalError(map[string]any{"details": "WritableIterable is closed", "extra": true})},
		{name: "other details", agentID: cursorAgentID, message: "Internal error", failure: sdk.NewInternalError(map[string]any{"details": "another stream is closed"})},
		{name: "different casing", agentID: cursorAgentID, message: "Internal error", failure: sdk.NewInternalError(map[string]any{"details": "writableIterable is closed"})},
		{name: "wrong message", agentID: cursorAgentID, message: "internal error", failure: &sdk.RequestError{Code: -32603, Message: "internal error", Data: map[string]any{"details": "WritableIterable is closed"}}},
		{name: "wrong code", agentID: cursorAgentID, message: "Internal error", failure: &sdk.RequestError{Code: -32000, Message: "Internal error", Data: map[string]any{"details": "WritableIterable is closed"}}},
		{name: "non-Cursor adapter", agentID: claudeAgentID, message: "Internal error", failure: sdk.NewInternalError(map[string]any{"details": "WritableIterable is closed"})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			events, err := runCursorPromptFailure(t, tc.agentID, tc.failure, false)
			if err != nil {
				t.Fatalf("Prompt returned an error: %v", err)
			}
			var promptFailure *AgentEvent
			for i := range events {
				if events[i].Type == streams.EventTypeError {
					promptFailure = &events[i]
					break
				}
			}
			if promptFailure == nil || promptFailure.ProviderError == nil ||
				promptFailure.ProviderError.Message != tc.message || promptFailure.ContinuationSafety != nil {
				t.Fatalf("events = %+v, want the generic retained error without continuation evidence", events)
			}
		})
	}
}

func TestCursorPromptStreamClosedRequiresRemoteResponse(t *testing.T) {
	local := sdk.NewInternalError(map[string]any{"details": "WritableIterable is closed"})
	if cursorPromptStreamClosed(local) {
		t.Fatal("local request error was treated as peer transport evidence")
	}
}

func runCursorPromptFailure(
	t *testing.T,
	agentID string,
	failure error,
	emitEvidence bool,
) ([]AgentEvent, error) {
	t.Helper()
	a, fake, conn := setupHandoffFakeAgent(t)
	a.agentID = agentID
	a.normalizer = NewNormalizer(agentID)
	a.dialect = newACPDialect(agentID)
	if err := a.Initialize(context.Background()); err != nil {
		t.Fatalf("initialize adapter: %v", err)
	}
	a.capabilities.LoadSession = true
	if _, err := a.NewSession(context.Background(), nil); err != nil {
		t.Fatalf("create session: %v", err)
	}
	_ = drainEvents(a)
	fake.promptFailure = failure
	done := make(chan error, 1)
	go func() { done <- a.Prompt(context.Background(), "prompt", nil, 7) }()
	select {
	case <-fake.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("prompt did not reach the fake agent")
	}
	if emitEvidence {
		sendCapturedUpdate(t, conn, `{"sessionId":"session-handoff","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"partial response"}}}`)
		sendCapturedUpdate(t, conn, `{"sessionId":"session-handoff","update":{"sessionUpdate":"tool_call","toolCallId":"read-1","title":"Read","kind":"read","status":"completed"}}`)
	}
	fake.releasePrompts()
	select {
	case err := <-done:
		return drainEvents(a), err
	case <-time.After(2 * time.Second):
		t.Fatal("prompt did not settle")
		return nil, nil
	}
}
