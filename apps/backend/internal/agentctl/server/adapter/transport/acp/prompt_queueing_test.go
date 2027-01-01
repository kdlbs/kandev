package acp

import (
	"context"
	"encoding/json"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// queueingFakeAgent holds its first session/prompt RPC open until the test
// releases it, so a second prompt must wait behind it instead of reaching the
// provider concurrently.
type queueingFakeAgent struct {
	concurrencyFakeAgent
	entered       chan promptCall
	replacementIn chan struct{}
	release       chan struct{}
	releaseOnce   sync.Once
	promptCount   atomic.Int32
	promptFailure error
}

type promptCall struct {
	number int
	text   string
}

func (f *queueingFakeAgent) releasePrompts() {
	f.releaseOnce.Do(func() { close(f.release) })
}

func (f *queueingFakeAgent) Prompt(_ context.Context, request sdk.PromptRequest) (sdk.PromptResponse, error) {
	call := int(f.promptCount.Add(1))
	var text string
	if len(request.Prompt) > 0 && request.Prompt[0].Text != nil {
		text = request.Prompt[0].Text.Text
	}
	f.entered <- promptCall{number: call, text: text}
	if call == 1 {
		select {
		case <-f.replacementIn:
		case <-f.release:
		}
	}
	return sdk.PromptResponse{StopReason: sdk.StopReasonEndTurn}, f.promptFailure
}

func (*queueingFakeAgent) NewSession(context.Context, sdk.NewSessionRequest) (sdk.NewSessionResponse, error) {
	return sdk.NewSessionResponse{SessionId: "session-handoff"}, nil
}

func setupQueueingFakeAgent(t *testing.T) (*Adapter, *queueingFakeAgent, *sdk.AgentSideConnection) {
	t.Helper()
	a := newTestAdapter()
	a.agentID = claudeAgentID
	a.normalizer = NewNormalizer(claudeAgentID)
	clientToAgentR, clientToAgentW := io.Pipe()
	agentToClientR, agentToClientW := io.Pipe()
	fake := &queueingFakeAgent{
		entered:       make(chan promptCall, 4),
		replacementIn: make(chan struct{}),
		release:       make(chan struct{}),
	}
	if err := a.Connect(clientToAgentW, agentToClientR); err != nil {
		t.Fatalf("connect adapter: %v", err)
	}
	conn := sdk.NewAgentSideConnection(fake, agentToClientW, clientToAgentR)
	t.Cleanup(func() {
		fake.releasePrompts()
		_ = a.Close()
		_ = clientToAgentW.Close()
		_ = agentToClientW.Close()
	})
	return a, fake, conn
}

// Compatibility aliases for fixtures shared with cursor provider-error tests.
type handoffFakeAgent = queueingFakeAgent

func setupHandoffFakeAgent(t *testing.T) (*Adapter, *handoffFakeAgent, *sdk.AgentSideConnection) {
	return setupQueueingFakeAgent(t)
}

func sendCapturedUpdate(t *testing.T, conn *sdk.AgentSideConnection, raw string) {
	t.Helper()
	var notification sdk.SessionNotification
	if err := json.Unmarshal([]byte(raw), &notification); err != nil {
		t.Fatalf("decode captured notification: %v", err)
	}
	if err := conn.SessionUpdate(context.Background(), notification); err != nil {
		t.Fatalf("send captured notification: %v", err)
	}
}

func waitForEventType(t *testing.T, a *Adapter, eventType string) AgentEvent {
	t.Helper()
	for {
		select {
		case event := <-a.updatesCh:
			if event.Type == eventType {
				return event
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for %q event", eventType)
		}
	}
}

func collectEventsUntilType(t *testing.T, a *Adapter, eventType string) []AgentEvent {
	t.Helper()
	var events []AgentEvent
	for {
		select {
		case event := <-a.updatesCh:
			events = append(events, event)
			if event.Type == eventType {
				return events
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for %q event; collected %+v", eventType, events)
		}
	}
}

func sendHumanForegroundIdle(t *testing.T, conn *sdk.AgentSideConnection) {
	t.Helper()
	sendCapturedUpdate(t, conn, `{
		"sessionId":"session-handoff",
		"update":{
			"sessionUpdate":"usage_update",
			"size":1000000,
			"used":23638,
			"_meta":{"_claude/origin":{"kind":"human"}}
		}
	}`)
}

// @covers AC-AGENTS-SUBAGENT-LIFECYCLE-003.1, AC-AGENTS-SUBAGENT-LIFECYCLE-003.2, AC-AGENTS-SUBAGENT-LIFECYCLE-003.7
func TestClaudePromptEndAfterForegroundIdleSettlesAsyncSubagent(t *testing.T) {
	a, fake, conn := setupQueueingFakeAgent(t)
	a.dialect = newACPDialect(claudeAgentID)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := a.Initialize(ctx); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	if _, err := a.NewSession(ctx, nil); err != nil {
		t.Fatalf("new session: %v", err)
	}

	firstDone := make(chan error, 1)
	go func() {
		firstDone <- a.Prompt(ctx, "launch a detached child", nil, 41)
	}()
	if call := <-fake.entered; call.number != 1 {
		t.Fatalf("first provider prompt call = %d, want 1", call.number)
	}
	sendQueueingSubagentLaunch(t, conn)
	launch := waitForEventType(t, a, streams.EventTypeToolCall)
	if launch.NormalizedPayload == nil || launch.NormalizedPayload.BackgroundWork() == nil ||
		launch.NormalizedPayload.BackgroundWork().WorkID != "subagent-1" {
		t.Fatalf("launch did not anchor its workload identity to the tool call: %+v", launch.NormalizedPayload)
	}
	sendQueueingSubagentAsyncUpdate(t, conn)
	update := waitForEventType(t, a, streams.EventTypeToolUpdate)
	if update.ToolCallID != "subagent-1" {
		t.Fatalf("async update tool call = %q, want subagent-1", update.ToolCallID)
	}
	sendHumanForegroundIdle(t, conn)
	_ = waitForEventType(t, a, streams.EventTypeForegroundIdle)
	fake.releasePrompts()

	events := collectEventsUntilType(t, a, streams.EventTypeComplete)
	settled := findClaudeSubagentEvent(events, "subagent-1")
	if settled == nil || settled.BackgroundWork == nil {
		t.Fatalf("prompt end did not settle the async subagent: %+v", events)
	}
	if settled.BackgroundWork.State != streams.RunStateCompleted ||
		settled.BackgroundWork.FinishedAt == nil {
		t.Fatalf("settlement observation = %+v, want completed with finish time", settled.BackgroundWork)
	}
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first prompt: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first prompt did not complete")
	}
}

func sendQueueingSubagentLaunch(t *testing.T, conn *sdk.AgentSideConnection) {
	t.Helper()
	sendCapturedUpdate(t, conn, `{
		"sessionId":"session-handoff",
		"update":{
			"sessionUpdate":"tool_call",
			"toolCallId":"subagent-1",
			"title":"Task",
			"kind":"other",
			"status":"in_progress",
			"rawInput":{"description":"detached child","prompt":"keep working","subagent_type":"general-purpose"},
			"_meta":{"claudeCode":{"toolName":"Agent"}}
		}
	}`)
}

func sendQueueingSubagentAsyncUpdate(t *testing.T, conn *sdk.AgentSideConnection) {
	t.Helper()
	sendCapturedUpdate(t, conn, `{
		"sessionId":"session-handoff",
		"update":{
			"sessionUpdate":"tool_call_update",
			"toolCallId":"subagent-1",
			"_meta":{"claudeCode":{"toolResponse":{
				"agentId":"agent-handoff-1",
				"agentType":"general-purpose",
				"status":"async_launched",
				"isAsync":true,
				"canReadOutputFile":false
			}}}
		}
	}`)
}

func TestHumanFollowupQueuesAfterForegroundIdleUntilPredecessorEnds(t *testing.T) {
	a, fake, conn := setupQueueingFakeAgent(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	if err := a.Initialize(ctx); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	if _, err := a.NewSession(ctx, nil); err != nil {
		t.Fatalf("new session: %v", err)
	}
	if !a.supportsPromptQueueing() {
		t.Fatal("test fixture should negotiate prompt queueing")
	}

	firstDone := make(chan error, 1)
	go func() {
		firstDone <- a.Prompt(ctx, "provider-owned foreground", nil, 1)
	}()
	<-fake.entered
	sendHumanForegroundIdle(t, conn)
	_ = waitForEventType(t, a, streams.EventTypeForegroundIdle)

	secondDone := make(chan error, 1)
	go func() {
		secondDone <- a.Prompt(ctx, "queued follow-up", nil, 2)
	}()
	select {
	case call := <-fake.entered:
		t.Fatalf("follow-up reached provider before predecessor ended: %+v", call)
	case <-time.After(100 * time.Millisecond):
	}

	fake.releasePrompts()
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first prompt: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first prompt did not return")
	}
	select {
	case call := <-fake.entered:
		if call.number != 2 || call.text != "queued follow-up" {
			t.Fatalf("queued follow-up = %+v, want call 2", call)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("queued follow-up did not run after provider released ownership")
	}
	select {
	case err := <-secondDone:
		if err != nil {
			t.Fatalf("second prompt: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second prompt did not return")
	}
}

func TestSyntheticWakeupSerializesBehindHumanPrompt(t *testing.T) {
	a, fake, _ := setupQueueingFakeAgent(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	if err := a.Initialize(ctx); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	sessionID, err := a.NewSession(ctx, nil)
	if err != nil {
		t.Fatalf("new session: %v", err)
	}
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- a.Prompt(ctx, "first human prompt", nil, 1)
	}()
	if call := <-fake.entered; call.number != 1 {
		t.Fatalf("first provider prompt call = %d, want 1", call.number)
	}
	a.fireWakeup(sessionID, "synthetic wakeup")
	select {
	case call := <-fake.entered:
		t.Fatalf("synthetic prompt raced the human prompt: %+v", call)
	case <-time.After(100 * time.Millisecond):
	}
	fake.releasePrompts()
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first prompt: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first prompt did not return")
	}
	select {
	case call := <-fake.entered:
		if call.number != 2 || call.text != "synthetic wakeup" {
			t.Fatalf("serialized wakeup = %+v, want call 2", call)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("synthetic wakeup did not run after the human prompt completed")
	}
}

func TestPromptQueueingCapabilityReflectsAdvertisement(t *testing.T) {
	for _, queueing := range []bool{true, false} {
		a := newTestAdapter()
		a.promptQueueing = agentAdvertisesPromptQueueing(promptQueueingCapabilities(queueing))
		if got := a.supportsPromptQueueing(); got != queueing {
			t.Fatalf("queueing=%t support=%t", queueing, got)
		}
		_ = a.Close()
	}
}

func promptQueueingCapabilities(queueing bool) sdk.AgentCapabilities {
	return sdk.AgentCapabilities{
		Meta: map[string]any{
			"claudeCode": map[string]any{promptQueueingMetaKey: queueing},
		},
	}
}

// TestAgentAdvertisesPromptQueueingFailsClosed covers every malformed shape the
// untyped `_meta` map can arrive in over the wire.
func TestAgentAdvertisesPromptQueueingFailsClosed(t *testing.T) {
	for _, test := range []struct {
		name string
		caps sdk.AgentCapabilities
	}{
		{name: "nil meta", caps: sdk.AgentCapabilities{}},
		{name: "empty meta", caps: sdk.AgentCapabilities{Meta: map[string]any{}}},
		{name: "namespace missing", caps: sdk.AgentCapabilities{Meta: map[string]any{"other": map[string]any{}}}},
		{name: "namespace not an object", caps: sdk.AgentCapabilities{Meta: map[string]any{"claudeCode": "yes"}}},
		{name: "namespace nil", caps: sdk.AgentCapabilities{Meta: map[string]any{"claudeCode": nil}}},
		{name: "key missing", caps: sdk.AgentCapabilities{Meta: map[string]any{"claudeCode": map[string]any{"toolName": "Monitor"}}}},
		{name: "value is a string", caps: sdk.AgentCapabilities{Meta: map[string]any{"claudeCode": map[string]any{promptQueueingMetaKey: "true"}}}},
		{name: "value is a number", caps: sdk.AgentCapabilities{Meta: map[string]any{"claudeCode": map[string]any{promptQueueingMetaKey: 1}}}},
		{name: "value is nil", caps: sdk.AgentCapabilities{Meta: map[string]any{"claudeCode": map[string]any{promptQueueingMetaKey: nil}}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if agentAdvertisesPromptQueueing(test.caps) {
				t.Fatalf("%s: advertised prompt queueing, want fail-closed false", test.name)
			}
		})
	}
}
