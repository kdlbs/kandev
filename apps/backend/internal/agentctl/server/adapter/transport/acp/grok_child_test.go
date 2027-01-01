package acp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	acpsdk "github.com/coder/acp-go-sdk"
	acpclient "github.com/kandev/kandev/internal/agentctl/server/acp"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type grokTestWire struct {
	t    *testing.T
	a    *Adapter
	peer *io.PipeWriter
}

func newGrokTestWire(t *testing.T, a *Adapter) *grokTestWire {
	t.Helper()
	input, peer := io.Pipe()
	t.Cleanup(func() {
		_ = input.Close()
		_ = peer.Close()
	})
	client := acpclient.NewClient(
		acpclient.WithUpdateHandler(a.enqueueACPUpdate),
		acpclient.WithExtensionNotificationHandler(a.handleExtensionNotification),
	)
	acpsdk.NewClientSideConnection(client, io.Discard, input,
		acpsdk.WithAllowedExtensionNotifications(grokSessionNotificationMethod))
	return &grokTestWire{t: t, a: a, peer: peer}
}

func (w *grokTestWire) sendLine(line string) {
	w.t.Helper()
	_, err := fmt.Fprintln(w.peer, line)
	require.NoError(w.t, err)
}

func (w *grokTestWire) sendUpdate(session, updateJSON string) {
	w.t.Helper()
	w.sendLine(fmt.Sprintf(
		`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":%q,"update":%s}}`,
		session, updateJSON,
	))
}

func (w *grokTestWire) barrier(session, marker string) []AgentEvent {
	w.t.Helper()
	update, err := json.Marshal(map[string]any{
		"sessionUpdate": "agent_message_chunk",
		"content":       map[string]any{"type": "text", "text": marker},
	})
	require.NoError(w.t, err)
	w.sendUpdate(session, string(update))
	var events []AgentEvent
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for {
		select {
		case event := <-w.a.Updates():
			events = append(events, event)
			if event.Type == streams.EventTypeMessageChunk && event.Role == "" && event.Text == marker {
				return events
			}
		case <-timer.C:
			w.t.Fatalf("timed out waiting for marker %q; events=%+v", marker, events)
		}
	}
}

func newGrokSubagentTestAdapter(t *testing.T) *Adapter {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{
		Level: "error", Format: "json", OutputPath: "stderr",
	})
	require.NoError(t, err)
	return newGrokTestAdapterWithLogger(t, log)
}

func newGrokTestAdapterWithLogger(t *testing.T, log *logger.Logger) *Adapter {
	t.Helper()
	a := NewAdapter(&shared.Config{
		AgentID: grokAgentID, WorkDir: "/tmp/test", AgentBackgroundWorkEnabled: true,
	}, log)
	a.mu.Lock()
	a.sessionID = "session-1"
	a.nativeGeneration = 1
	a.mu.Unlock()
	t.Cleanup(func() { _ = a.Close() })
	return a
}

func newGrokObservedAdapter(t *testing.T) (*Adapter, *observer.ObservedLogs) {
	t.Helper()
	core, observed := observer.New(zapcore.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	return newGrokTestAdapterWithLogger(t, log), observed
}

func replayGrokFixtureWire(t *testing.T, a *Adapter, fixture, marker string) []AgentEvent {
	t.Helper()
	wire := newGrokTestWire(t, a)
	file, err := os.Open("testdata/" + fixture)
	require.NoError(t, err)
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); line != "" {
			wire.sendLine(line)
		}
	}
	require.NoError(t, scanner.Err())
	return wire.barrier("session-1", marker)
}

func grokLatestCards(events []AgentEvent) map[string]AgentEvent {
	cards := map[string]AgentEvent{}
	for _, event := range events {
		if event.NormalizedPayload != nil && event.NormalizedPayload.SubagentTask() != nil {
			cards[event.ToolCallID] = event
		}
	}
	return cards
}

func grokWorkloads(events []AgentEvent) []*streams.WorkloadRunObservation {
	var observations []*streams.WorkloadRunObservation
	for i := range events {
		if events[i].BackgroundWork != nil {
			observations = append(observations, events[i].BackgroundWork)
		}
	}
	return observations
}

func TestGrokSubagentForegroundReplay(t *testing.T) {
	a := newGrokSubagentTestAdapter(t)
	events := replayGrokFixtureWire(t, a, "grok-subagents-foreground.jsonl", "__foreground_done__")

	for _, event := range events {
		require.Equal(t, "session-1", event.SessionID, "Grok child event leaked: %+v", event)
	}
	cards := grokLatestCards(events)
	for _, tc := range []struct {
		callID, childID, description string
		toolCount                    int
		duration                     int64
	}{
		{"call-1", "session-2", "Count items in one.txt", 1, 11054},
		{"call-2", "session-3", "Count items in two.txt", 2, 13125},
	} {
		card, ok := cards[tc.callID]
		require.True(t, ok, "missing card %s", tc.callID)
		task := card.NormalizedPayload.SubagentTask()
		require.Equal(t, "grok", task.Provider)
		require.Equal(t, tc.description, task.Description)
		require.Equal(t, "Read the assigned file.", task.Prompt)
		require.Equal(t, "general-purpose", task.SubagentType)
		require.Equal(t, "grok-4.7-high", task.Model)
		require.Equal(t, tc.childID, task.ChildSessionID)
		require.Equal(t, "completed", task.Status)
		require.Equal(t, "Sanitized text.", task.ResultText)
		require.Equal(t, tc.duration, task.DurationMs)
		require.NotNil(t, task.ToolUseCount)
		require.Equal(t, tc.toolCount, *task.ToolUseCount)
		require.Zero(t, task.TotalTokens)
		require.False(t, task.IsAsync)
		require.Equal(t, toolStatusComplete, card.ToolStatus)
	}

	parentMessages := map[string]int{}
	childTools := map[string]string{}
	for _, event := range events {
		if event.Type == streams.EventTypeMessageChunk && event.Role == "" &&
			event.Text == "Sanitized text." && event.ParentToolCallID != "" {
			parentMessages[event.ParentToolCallID]++
		}
		if event.ToolCallID == "call-3" || event.ToolCallID == "call-4" {
			childTools[event.ToolCallID] = event.ParentToolCallID
		}
		if event.ToolCallID == "call-5" {
			childTools[event.ToolCallID] = event.ParentToolCallID
		}
	}
	require.Equal(t, 2, parentMessages["call-1"])
	require.Equal(t, 2, parentMessages["call-2"])
	require.Equal(t, "call-1", childTools["call-3"])
	require.Equal(t, "call-2", childTools["call-4"])
	require.Equal(t, "call-2", childTools["call-5"])
	for _, event := range events {
		if event.Type == streams.EventTypeMessageChunk && event.Role == "user" {
			t.Fatalf("Grok echoed user prompt reached the conversation: %+v", event)
		}
	}

	observations := grokWorkloads(events)
	require.Len(t, observations, 4)
	for _, observation := range observations {
		require.Equal(t, streams.WorkloadKindSubagent, observation.Kind)
		require.True(t, observation.Capabilities.Transcript)
		require.Equal(t, observation.WorkID, observation.RunID)
	}
	seenRunning := map[string]bool{}
	seenCompleted := map[string]string{}
	for _, observation := range observations {
		switch observation.State {
		case streams.RunStateCompleted:
			seenCompleted[observation.WorkID] = observation.SourceCallID
		case streams.RunStateRunning:
			seenRunning[observation.WorkID] = true
		default:
			t.Fatalf("unexpected foreground workload state: %+v", observation)
		}
	}
	require.Equal(t, map[string]bool{"session-2": true, "session-3": true}, seenRunning)
	require.Equal(t, map[string]string{"session-2": "call-1", "session-3": "call-2"}, seenCompleted)
}

func TestGrokSubagentBackgroundReplay(t *testing.T) {
	a := newGrokSubagentTestAdapter(t)
	events := replayGrokFixtureWire(t, a, "grok-subagents-background.jsonl", "__background_done__")

	for _, event := range events {
		require.Equal(t, "session-1", event.SessionID, "Grok child event leaked: %+v", event)
	}
	var detachedEvent, finishEvent *AgentEvent
	for i := range events {
		event := &events[i]
		if event.NormalizedPayload == nil || event.NormalizedPayload.SubagentTask() == nil ||
			event.ToolCallID != "call-1" {
			continue
		}
		task := event.NormalizedPayload.SubagentTask()
		if !task.IsAsync && task.Status == subagentAsyncLaunchedStatus {
			t.Fatalf("background launch lost detached state: %+v", task)
		}
		if task.IsAsync && task.Status == subagentAsyncLaunchedStatus && detachedEvent == nil {
			require.Equal(t, toolStatusComplete, event.ToolStatus)
			require.Empty(t, task.ResultText)
			detachedEvent = event
		}
		if task.Status == "completed" {
			finishEvent = event
		}
	}
	require.NotNil(t, detachedEvent, "missing detached background launch card update")
	require.NotNil(t, finishEvent, "missing finish outcome for background child")
	require.Less(t, detachedIndex(events, *detachedEvent), finishIndex(events, *finishEvent))
	card := grokLatestCards(events)["call-1"]
	task := card.NormalizedPayload.SubagentTask()
	require.Equal(t, "completed", task.Status)
	require.Equal(t, "Sanitized text.", task.ResultText)
	require.Equal(t, int64(3332), task.DurationMs)
	require.NotNil(t, task.ToolUseCount)
	require.Equal(t, 2, *task.ToolUseCount)
	require.Zero(t, task.TotalTokens)
	require.True(t, task.IsAsync)
	require.Equal(t, "session-2", task.ChildSessionID)

	observations := grokWorkloads(events)
	require.Len(t, observations, 2)
	require.Equal(t, streams.RunStateRunning, observations[0].State)
	require.Equal(t, streams.RunStateCompleted, observations[1].State)
	require.Equal(t, observations[0].WorkID, observations[1].WorkID)
	require.Equal(t, "call-1", observations[1].SourceCallID)
	require.True(t, observations[1].Capabilities.Transcript)
}

func detachedIndex(events []AgentEvent, target AgentEvent) int {
	for i := range events {
		if events[i].ToolCallID == target.ToolCallID &&
			events[i].NormalizedPayload != nil &&
			events[i].NormalizedPayload.SubagentTask() != nil &&
			events[i].NormalizedPayload.SubagentTask().Status == subagentAsyncLaunchedStatus {
			return i
		}
	}
	return -1
}

func finishIndex(events []AgentEvent, target AgentEvent) int {
	for i := range events {
		if events[i].ToolCallID == target.ToolCallID &&
			events[i].NormalizedPayload != nil &&
			events[i].NormalizedPayload.SubagentTask() != nil &&
			events[i].NormalizedPayload.SubagentTask().Status == "completed" {
			return i
		}
	}
	return -1
}

func TestGrokSubagentPreBindingFramesAndNewlineIDs(t *testing.T) {
	a := newGrokSubagentTestAdapter(t)
	wire := newGrokTestWire(t, a)
	callID := "call-1\npart-two"
	childToolID := "call-3\npart-two"
	callJSON, _ := json.Marshal(callID)
	spawn := map[string]any{
		"sessionId": "session-1",
		"update": map[string]any{
			"sessionUpdate":     "subagent_spawned",
			"child_session_id":  "session-2",
			"parent_session_id": "session-1",
			"subagent_type":     "general-purpose",
			"description":       "Count items in one.txt",
			"model":             "grok-4.7-high",
		},
	}
	spawnJSON, _ := json.Marshal(spawn)
	wire.sendUpdate("session-1", fmt.Sprintf(
		`{"sessionUpdate":"tool_call","toolCallId":%s,"title":"spawn_subagent","rawInput":{"prompt":"Read the assigned file.","description":"Count items in one.txt"},"_meta":{"x.ai/tool":{"name":"spawn_subagent"}}}`,
		callJSON,
	))
	wire.sendLine(fmt.Sprintf(`{"jsonrpc":"2.0","method":%q,"params":%s}`, grokSessionNotificationMethod, spawnJSON))
	wire.sendUpdate("session-2", `{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"pre-binding child text"}}`)
	wire.sendUpdate("session-2", fmt.Sprintf(
		`{"sessionUpdate":"tool_call","toolCallId":%q,"title":"read_file","rawInput":{"target_file":"/workspace/one.txt"}}`,
		childToolID,
	))
	beforeBind := wire.barrier("session-1", "__before_binding__")
	for _, event := range beforeBind {
		if event.ParentToolCallID == callID {
			t.Fatalf("pre-binding child frame escaped before binding: %+v", event)
		}
		if event.Type == streams.EventTypeMessageChunk && event.Text == "pre-binding child text" {
			t.Fatalf("pre-binding child text leaked: %+v", event)
		}
		if event.ToolCallID == childToolID {
			t.Fatalf("pre-binding child tool leaked: %+v", event)
		}
	}

	wire.sendUpdate("session-2", fmt.Sprintf(
		`{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"echoed prompt"},"_meta":{"taskCallId":%s,"messageId":"message-1"}}`,
		callJSON,
	))
	afterBind := wire.barrier("session-1", "__after_binding__")
	var textFound, toolFound bool
	for _, event := range afterBind {
		require.Equal(t, "session-1", event.SessionID)
		if event.Type == streams.EventTypeMessageChunk && event.Text == "pre-binding child text" {
			textFound = true
			require.Equal(t, callID, event.ParentToolCallID)
		}
		if event.Type == streams.EventTypeToolCall && event.ToolCallID == childToolID {
			toolFound = true
			require.Equal(t, callID, event.ParentToolCallID)
		}
		if event.Type == streams.EventTypeMessageChunk && event.Role == "user" {
			t.Fatalf("echoed child prompt leaked: %+v", event)
		}
	}
	require.True(t, textFound, "buffered child text was not routed after binding")
	require.True(t, toolFound, "buffered child tool was not routed after binding")
}

func TestGrokSubagentUnknownSessionID(t *testing.T) {
	a, observed := newGrokObservedAdapter(t)
	wire := newGrokTestWire(t, a)
	wire.sendUpdate("session-unknown", `{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"secret-unknown-content"}}`)
	events := wire.barrier("session-1", "__unknown_done__")
	for _, event := range events {
		require.NotEqual(t, "secret-unknown-content", event.Text)
		require.NotEqual(t, "session-unknown", event.SessionID)
	}
	entries := observed.FilterMessage("dropping Grok child notification frames").All()
	require.Len(t, entries, 1)
	fields := entries[0].ContextMap()
	require.Equal(t, "session-unknown", fields["session_id"])
	require.Equal(t, int64(1), fields["count"])
	require.NotContains(t, fmt.Sprint(fields), "secret-unknown-content")
}

func TestGrokSubagentBufferOverflowAndNeverBinding(t *testing.T) {
	t.Run("overflow is bounded and logged without content", func(t *testing.T) {
		a, observed := newGrokObservedAdapter(t)
		wire := newGrokTestWire(t, a)
		spawn := `{"sessionId":"session-1","update":{"sessionUpdate":"subagent_spawned","child_session_id":"session-2","parent_session_id":"session-1","description":"Overflow child"}}`
		wire.sendLine(fmt.Sprintf(`{"jsonrpc":"2.0","method":%q,"params":%s}`, grokSessionNotificationMethod, spawn))
		for i := 0; i < maxGrokPendingChildFrames+20; i++ {
			wire.sendUpdate("session-2", fmt.Sprintf(
				`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"overflow-secret-%d"}}`, i,
			))
		}
		wire.barrier("session-1", "__overflow_spawn__")
		entries := observed.FilterMessage("dropping Grok child notification frames").All()
		require.Len(t, entries, 1)
		fields := entries[0].ContextMap()
		require.Equal(t, "session-2", fields["session_id"])
		require.Equal(t, int64(1), fields["count"])
		require.NotContains(t, fmt.Sprint(fields), "overflow-secret")

		a.mu.RLock()
		child := a.grokChildren.children["session-2"]
		pending := 0
		if child != nil {
			pending = len(child.pending)
		}
		pendingBytes := 0
		if child != nil {
			pendingBytes = child.pendingBytes
		}
		a.mu.RUnlock()
		require.LessOrEqual(t, pending, maxGrokPendingChildFrames)
		require.LessOrEqual(t, pendingBytes, maxGrokPendingChildBytes)
	})

	t.Run("never binding is dropped once on replacement", func(t *testing.T) {
		a, observed := newGrokObservedAdapter(t)
		wire := newGrokTestWire(t, a)
		spawn := `{"sessionId":"session-1","update":{"sessionUpdate":"subagent_spawned","child_session_id":"session-2","parent_session_id":"session-1","description":"Never bound"}}`
		wire.sendLine(fmt.Sprintf(`{"jsonrpc":"2.0","method":%q,"params":%s}`, grokSessionNotificationMethod, spawn))
		wire.sendUpdate("session-2", `{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"never-secret-1"}}`)
		wire.sendUpdate("session-2", `{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"never-secret-2"}}`)
		wire.barrier("session-1", "__never_bound__")
		a.mu.Lock()
		a.advanceNativeGenerationLocked("session-replacement")
		a.mu.Unlock()
		entries := observed.FilterMessage("dropping Grok child notification frames").All()
		require.Len(t, entries, 1)
		fields := entries[0].ContextMap()
		require.Equal(t, "session-2", fields["session_id"])
		require.Equal(t, int64(2), fields["count"])
		require.NotContains(t, fmt.Sprint(fields), "never-secret")
		a.mu.RLock()
		require.Nil(t, a.grokChildren)
		require.Equal(t, "session-replacement", a.grokReplacementRoot)
		a.mu.RUnlock()
	})
}

func TestGrokSubagentFinishAfterPromptEnded(t *testing.T) {
	a := newGrokSubagentTestAdapter(t)
	a.promptTurnMu.Lock()
	a.promptTurn = &promptTurnState{promptGeneration: 7}
	a.promptTurnMu.Unlock()
	wire := newGrokTestWire(t, a)
	wire.sendUpdate("session-1", `{"sessionUpdate":"tool_call","toolCallId":"call-1","title":"spawn_subagent","rawInput":{"prompt":"Read the assigned file.","description":"Count items in one.txt"},"_meta":{"x.ai/tool":{"name":"spawn_subagent"}}}`)
	spawn := `{"sessionId":"session-1","update":{"sessionUpdate":"subagent_spawned","child_session_id":"session-2","parent_session_id":"session-1","subagent_type":"general-purpose","description":"Count items in one.txt","model":"grok-4.7-high"}}`
	wire.sendLine(fmt.Sprintf(`{"jsonrpc":"2.0","method":%q,"params":%s}`, grokSessionNotificationMethod, spawn))
	wire.sendUpdate("session-2", `{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"echo"},"_meta":{"taskCallId":"call-1"}}`)
	wire.sendUpdate("session-1", `{"sessionUpdate":"tool_call_update","toolCallId":"call-1","status":"completed","rawInput":{"prompt":"Read the assigned file.","description":"Count items in one.txt"},"rawOutput":{"type":"Text","text":"background"},"_meta":{"x.ai/tool":{"name":"spawn_subagent"}}}`)
	wire.barrier("session-1", "__before_finish__")
	a.promptTurnMu.Lock()
	a.promptTurn = nil
	a.promptTurnMu.Unlock()
	finish := `{"sessionId":"session-1","update":{"sessionUpdate":"subagent_finished","child_session_id":"session-2","status":"completed","tool_calls":1,"duration_ms":1234,"tokens_used":0,"output":"finished after prompt"}}`
	wire.sendLine(fmt.Sprintf(`{"jsonrpc":"2.0","method":%q,"params":%s}`, grokSessionNotificationMethod, finish))
	events := wire.barrier("session-1", "__after_finish__")
	card := grokLatestCards(events)["call-1"]
	require.NotEmpty(t, card.NormalizedPayload, "finish after prompt end did not emit a card update")
	task := card.NormalizedPayload.SubagentTask()
	require.Equal(t, "completed", task.Status)
	require.Equal(t, "finished after prompt", task.ResultText)
	require.Equal(t, int64(1234), task.DurationMs)
	require.NotNil(t, task.ToolUseCount)
	require.Equal(t, 1, *task.ToolUseCount)
}

func TestGrokSubagentUnrecognizedFinishStatus(t *testing.T) {
	a := newGrokSubagentTestAdapter(t)
	wire := newGrokTestWire(t, a)
	wire.sendUpdate("session-1", `{"sessionUpdate":"tool_call","toolCallId":"call-1","title":"spawn_subagent","rawInput":{"prompt":"Read the assigned file.","description":"Count items in one.txt"},"_meta":{"x.ai/tool":{"name":"spawn_subagent"}}}`)
	spawn := `{"sessionId":"session-1","update":{"sessionUpdate":"subagent_spawned","child_session_id":"session-2","parent_session_id":"session-1","subagent_type":"general-purpose","description":"Count items in one.txt"}}`
	wire.sendLine(fmt.Sprintf(`{"jsonrpc":"2.0","method":%q,"params":%s}`, grokSessionNotificationMethod, spawn))
	wire.sendUpdate("session-2", `{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"echo"},"_meta":{"taskCallId":"call-1"}}`)
	finish := `{"sessionId":"session-1","update":{"sessionUpdate":"subagent_finished","child_session_id":"session-2","status":"failed","tool_calls":0,"duration_ms":50,"tokens_used":0,"output":"partial"}}`
	wire.sendLine(fmt.Sprintf(`{"jsonrpc":"2.0","method":%q,"params":%s}`, grokSessionNotificationMethod, finish))
	events := wire.barrier("session-1", "__unrecognized_done__")
	card := grokLatestCards(events)["call-1"]
	require.NotEmpty(t, card.NormalizedPayload)
	task := card.NormalizedPayload.SubagentTask()
	require.Equal(t, "unknown", task.Status)
	require.Equal(t, "partial", task.ResultText)
	require.Equal(t, int64(50), task.DurationMs)
	require.NotNil(t, task.ToolUseCount)
	require.Equal(t, 0, *task.ToolUseCount)
	require.Zero(t, task.TotalTokens)
	observations := grokWorkloads(events)
	require.NotEmpty(t, observations)
	last := observations[len(observations)-1]
	require.Equal(t, streams.RunStateUnknown, last.State)
	require.Equal(t, "call-1", last.SourceCallID)
	require.NotEqual(t, streams.RunStateFailed, last.State)
}

func TestGrokSubagentRootFramesAcrossLoadResumeAndReplacement(t *testing.T) {
	t.Run("root frames during load", func(t *testing.T) {
		a := newGrokSubagentTestAdapter(t)
		a.mu.Lock()
		a.isLoadingSession = true
		a.loadingSessionID = "session-1"
		a.sessionID = "previous-session"
		a.mu.Unlock()
		a.handleACPUpdate(acpsdk.SessionNotification{
			SessionId: "session-1",
			Update: acpsdk.SessionUpdate{AvailableCommandsUpdate: &acpsdk.SessionAvailableCommandsUpdate{
				AvailableCommands: []acpsdk.AvailableCommand{{Name: "commit", Description: "Commit"}},
			}},
		}, 0)
		events := drainEvents(a)
		require.Len(t, events, 1)
		require.Equal(t, streams.EventTypeAvailableCommands, events[0].Type)
		require.Equal(t, "session-1", events[0].SessionID)

		a.mu.Lock()
		a.isLoadingSession = false
		a.loadingSessionID = ""
		a.sessionID = "session-1"
		a.mu.Unlock()
		a.handleACPUpdate(acpsdk.SessionNotification{
			SessionId: "session-1",
			Update: acpsdk.SessionUpdate{AgentMessageChunk: &acpsdk.SessionUpdateAgentMessageChunk{
				Content: acpsdk.TextBlock("after-load"),
			}},
		}, 0)
		events = drainEvents(a)
		require.Len(t, events, 1)
		require.Equal(t, "after-load", events[0].Text)
		require.Equal(t, "session-1", events[0].SessionID)
	})

	t.Run("root frames during resume", func(t *testing.T) {
		a := newGrokSubagentTestAdapter(t)
		a.mu.Lock()
		a.grokChildren = newGrokChildTracker("session-1", a.nativeGeneration)
		a.grokChildren.children["session-2"] = &grokChild{sessionID: "session-2", callID: "call-1", bound: true}
		a.grokChildren.byCall["call-1"] = a.grokChildren.children["session-2"]
		a.mu.Unlock()
		retired := a.finishNativeSessionResume("session-1")
		require.Empty(t, retired)
		a.handleACPUpdate(acpsdk.SessionNotification{
			SessionId: "session-1",
			Update: acpsdk.SessionUpdate{AgentMessageChunk: &acpsdk.SessionUpdateAgentMessageChunk{
				Content: acpsdk.TextBlock("after-resume"),
			}},
		}, 0)
		events := drainEvents(a)
		require.Len(t, events, 1)
		require.Equal(t, "after-resume", events[0].Text)
		a.mu.RLock()
		tracker := a.grokChildren
		a.mu.RUnlock()
		if tracker != nil {
			require.Empty(t, tracker.byCall)
		}
		a.handleACPUpdate(acpsdk.SessionNotification{
			SessionId: "session-2",
			Update: acpsdk.SessionUpdate{AgentMessageChunk: &acpsdk.SessionUpdateAgentMessageChunk{
				Content: acpsdk.TextBlock("stale child"),
			}},
		}, 0)
		require.Empty(t, drainEvents(a))
	})

	t.Run("root frames during replacement", func(t *testing.T) {
		a := newGrokSubagentTestAdapter(t)
		a.mu.Lock()
		a.grokChildren = newGrokChildTracker("session-1", a.nativeGeneration)
		a.grokChildren.children["session-2"] = &grokChild{sessionID: "session-2", callID: "call-1", bound: true}
		a.grokChildren.byCall["call-1"] = a.grokChildren.children["session-2"]
		a.advanceNativeGenerationLocked("session-2")
		a.mu.Unlock()
		a.handleACPUpdate(acpsdk.SessionNotification{
			SessionId: "session-2",
			Update: acpsdk.SessionUpdate{AgentMessageChunk: &acpsdk.SessionUpdateAgentMessageChunk{
				Content: acpsdk.TextBlock("replacement root"),
			}},
		}, 0)
		events := drainEvents(a)
		require.Len(t, events, 1)
		require.Equal(t, "replacement root", events[0].Text)
		require.Equal(t, "session-2", events[0].SessionID)
		a.mu.Lock()
		a.sessionID = "session-2"
		a.mu.Unlock()
		a.handleACPUpdate(acpsdk.SessionNotification{
			SessionId: "session-1",
			Update: acpsdk.SessionUpdate{AgentMessageChunk: &acpsdk.SessionUpdateAgentMessageChunk{
				Content: acpsdk.TextBlock("stale old root"),
			}},
		}, 0)
		require.Empty(t, drainEvents(a))
		a.mu.RLock()
		tracker := a.grokChildren
		a.mu.RUnlock()
		if tracker != nil {
			require.Empty(t, tracker.byCall)
			require.Empty(t, tracker.children)
		}
	})
}

func TestGrokSubagentExtensionIgnoresUnsupportedUpdates(t *testing.T) {
	a := newGrokSubagentTestAdapter(t)
	wire := newGrokTestWire(t, a)
	params := map[string]any{
		"sessionId": "session-1",
		"update": map[string]any{
			"sessionUpdate":    "subagent_updated",
			"child_session_id": "session-2",
			"output":           "unsupported secret",
		},
	}
	encoded, err := json.Marshal(params)
	require.NoError(t, err)
	wire.sendLine(fmt.Sprintf(`{"jsonrpc":"2.0","method":%q,"params":%s}`, grokSessionNotificationMethod, encoded))
	events := wire.barrier("session-1", "__unsupported_done__")
	for _, event := range events {
		require.NotEqual(t, "unsupported secret", event.Text)
		require.Nil(t, event.BackgroundWork)
	}
}

const (
	grokTestLaunch = `{"sessionUpdate":"tool_call","toolCallId":"call-1","title":"spawn_subagent","rawInput":{"prompt":"Read.","description":"Count items"},"_meta":{"x.ai/tool":{"name":"spawn_subagent"}}}`
	grokTestSpawn  = `{"jsonrpc":"2.0","method":"_x.ai/session_notification","params":{"sessionId":"session-1","update":{"sessionUpdate":"subagent_spawned","child_session_id":"session-2","parent_session_id":"session-1","description":"Count items"}}}`
	grokTestFinish = `{"jsonrpc":"2.0","method":"_x.ai/session_notification","params":{"sessionId":"session-1","update":{"sessionUpdate":"subagent_finished","child_session_id":"session-2","status":"completed","output":"done"}}}`
	grokTestBind   = `{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"echo"},"_meta":{"taskCallId":"call-1"}}`
)

func lastGrokWorkload(t *testing.T, events []AgentEvent) *streams.WorkloadRunObservation {
	t.Helper()
	observations := grokWorkloads(events)
	require.NotEmpty(t, observations)
	return observations[len(observations)-1]
}

func TestGrokSubagentFinishWithoutBindingSettlesWorkload(t *testing.T) {
	a := newGrokSubagentTestAdapter(t)
	wire := newGrokTestWire(t, a)
	wire.sendUpdate("session-1", grokTestLaunch)
	wire.sendLine(grokTestSpawn)
	wire.sendLine(grokTestFinish)
	last := lastGrokWorkload(t, wire.barrier("session-1", "__finished__"))
	require.Equal(t, "session-2", last.WorkID)
	require.Equal(t, streams.RunStateCompleted, last.State)

	wire.sendUpdate("session-2", grokTestBind)
	card := grokLatestCards(wire.barrier("session-1", "__bound__"))["call-1"]
	require.NotNil(t, card.NormalizedPayload)
	require.Equal(t, "done", card.NormalizedPayload.SubagentTask().ResultText)
}

func TestGrokSubagentFailedLaunchSettlesWorkload(t *testing.T) {
	a := newGrokSubagentTestAdapter(t)
	wire := newGrokTestWire(t, a)
	wire.sendUpdate("session-1", grokTestLaunch)
	wire.sendLine(grokTestSpawn)
	wire.sendUpdate("session-2", grokTestBind)
	wire.sendUpdate("session-1", `{"sessionUpdate":"tool_call_update","toolCallId":"call-1","status":"failed","_meta":{"x.ai/tool":{"name":"spawn_subagent"}}}`)
	last := lastGrokWorkload(t, wire.barrier("session-1", "__failed__"))
	require.Equal(t, "session-2", last.WorkID)
	require.Equal(t, streams.RunStateFailed, last.State)
}

func TestGrokSubagentUnknownSessionLogsOnce(t *testing.T) {
	a, observed := newGrokObservedAdapter(t)
	wire := newGrokTestWire(t, a)
	for range 5 {
		wire.sendUpdate("session-unknown", `{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"x"}}`)
	}
	wire.barrier("session-1", "__unknown_done__")
	require.Len(t, observed.FilterMessage("dropping Grok child notification frames").All(), 1)
}

func TestGrokSubagentRootFramesWhileReplacementIsPending(t *testing.T) {
	a := newGrokSubagentTestAdapter(t)
	a.mu.Lock()
	a.advanceNativeGenerationLocked("session-1")
	a.sessionCreationPending = true
	a.mu.Unlock()
	a.handleACPUpdate(acpsdk.SessionNotification{
		SessionId: "session-next",
		Update: acpsdk.SessionUpdate{AvailableCommandsUpdate: &acpsdk.SessionAvailableCommandsUpdate{
			AvailableCommands: []acpsdk.AvailableCommand{{Name: "commit", Description: "Commit"}},
		}},
	}, 0)
	events := drainEvents(a)
	require.Len(t, events, 1)
	require.Equal(t, streams.EventTypeAvailableCommands, events[0].Type)
}
