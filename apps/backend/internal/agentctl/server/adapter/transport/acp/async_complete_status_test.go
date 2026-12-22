package acp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const codexMCPStartupToolCallFrame = `{"sessionId":"session","update":{"sessionUpdate":"tool_call","toolCallId":"mcp_startup.server.550e8400-e29b-41d4-a716-446655440000","title":"mcp__server__startup","kind":"other","status":"failed","content":[{"type":"content","content":{"type":"text","text":"[codex-acp forwarded startup error] MCP server ` + "`server`" + ` failed to start: https://secret.example/?token=sk-proj-secret"}}]}}`

func codexMCPStartupNotification(t *testing.T, toolCallID, title string) acp.SessionNotification {
	t.Helper()
	frame := strings.Replace(codexMCPStartupToolCallFrame, "mcp_startup.server.550e8400-e29b-41d4-a716-446655440000", toolCallID, 1)
	frame = strings.Replace(frame, "mcp__server__startup", title, 1)
	var notification acp.SessionNotification
	if err := json.Unmarshal([]byte(frame), &notification); err != nil {
		t.Fatalf("decode pinned Codex ACP startup report: %v", err)
	}
	return notification
}

func TestCodexMCPStartupWarningDoesNotArmAsyncTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		setAsyncTurnCompleteIdleForTest(t, 10*time.Millisecond)
		a := newTestAdapterForAgent(codexAgentID)
		defer func() { _ = a.Close() }()
		a.mu.Lock()
		a.sessionID = "session"
		a.mu.Unlock()

		a.handleACPUpdate(codexMCPStartupNotification(
			t, "mcp_startup.server.550e8400-e29b-41d4-a716-446655440000", "mcp__server__startup",
		), 0)
		a.asyncTurnMu.Lock()
		_, reportFinalizerCreated := a.asyncTurnFinalizers["session"]
		a.asyncTurnMu.Unlock()
		if reportFinalizerCreated {
			t.Fatal("Codex MCP startup report created an async turn finalizer")
		}
		var report *AgentEvent
		for _, event := range drainEvents(a) {
			if event.Type == "mcp_startup_warning" {
				eventCopy := event
				report = &eventCopy
			}
		}
		if report == nil {
			t.Fatal("expected a session startup warning event")
		}
		if report.ToolCallID != "mcp_startup.server.550e8400-e29b-41d4-a716-446655440000" {
			t.Fatalf("report ID = %q, want the ACP startup report ID", report.ToolCallID)
		}
		if strings.Contains(report.Text, "secret.example") || strings.Contains(report.Text, "sk-proj-secret") {
			t.Fatalf("startup warning retained provider detail: %q", report.Text)
		}

		turn := acp.SessionUpdateToolCall{
			ToolCallId: "genuine-failed-tool",
			Title:      "mcp__server__startup",
			Kind:       acp.ToolKindOther,
			Status:     acp.ToolCallStatus("failed"),
		}
		a.handleACPUpdate(makeNotification("genuine", acp.SessionUpdate{ToolCall: &turn}), 0)
		a.asyncTurnMu.Lock()
		genuineFinalizer := a.asyncTurnFinalizers["genuine"]
		a.asyncTurnMu.Unlock()
		if genuineFinalizer == nil || len(genuineFinalizer.activeTools) != 1 {
			t.Fatal("ordinary failed tool with a similar title did not remain tracked as tool activity")
		}
		ordinaryToolCall := false
		for _, event := range drainEvents(a) {
			if event.Type == streams.EventTypeToolCall && event.ToolCallID == "genuine-failed-tool" {
				ordinaryToolCall = true
			}
		}
		if !ordinaryToolCall {
			t.Fatal("ordinary failed tool with a similar title was not emitted as a tool call")
		}

		a.mu.Lock()
		_, promptTurn := a.registerPromptTurn(context.Background(), 42)
		a.mu.Unlock()
		defer a.clearPromptTurn(promptTurn)
		a.handleACPUpdate(codexMCPStartupNotification(
			t, "mcp_startup.server.550e8400-e29b-41d4-a716-446655440001", "mcp__server__startup",
		), 42)
		for _, event := range drainEvents(a) {
			if event.Type != "mcp_startup_warning" || event.ToolCallID != "mcp_startup.server.550e8400-e29b-41d4-a716-446655440001" {
				continue
			}
			if event.PromptGeneration != 0 {
				t.Fatalf("startup warning prompt generation = %d, want 0 while prompt generation 42 is active", event.PromptGeneration)
			}
			promptTurn.evidenceMu.Lock()
			capacityToolCount := len(promptTurn.capacityTools)
			capacityUnknown := promptTurn.capacityUnknown
			continuationUnsafe := promptTurn.continuationUnsafe
			promptTurn.evidenceMu.Unlock()
			if capacityToolCount != 0 || capacityUnknown || continuationUnsafe {
				t.Fatalf("startup report contaminated prompt evidence: tools=%d unknown=%t continuationUnsafe=%t", capacityToolCount, capacityUnknown, continuationUnsafe)
			}
			return
		}
		t.Fatal("startup report during an active prompt was not emitted as a warning")
	})
}

// drainAdapterEventsWithoutComplete returns every event delivered within one
// idle window and reports whether a synthetic completion arrived.
func drainAdapterEventsWithoutComplete(
	t *testing.T,
	a *Adapter,
	window time.Duration,
) (events []AgentEvent, completed int) {
	t.Helper()
	time.Sleep(window)
	synctest.Wait()
	for {
		select {
		case event := <-a.updatesCh:
			if event.Type == streams.EventTypeComplete {
				completed++
				continue
			}
			events = append(events, event)
		default:
			return events, completed
		}
	}
}

// TestAsyncTurnComplete_StatuslessToolUpdateDoesNotHoldTurnOpen reproduces the
// recovered seq 1173 frame shape: a metadata-only tool_call_update for a tool
// the adapter already retired. A following foreground tool cycle must still
// produce exactly one synthetic completion.
func TestAsyncTurnComplete_StatuslessToolUpdateDoesNotHoldTurnOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		setAsyncTurnCompleteIdleForTest(t, 10*time.Millisecond)
		a := newTestAdapter()
		defer func() { _ = a.Close() }()

		a.maybeScheduleAsyncTurnComplete(AgentEvent{
			Type: streams.EventTypeMessageChunk, SessionID: "session", Text: "follow-up output",
		})
		// PostToolUse metadata-only update: no status, no content, no title.
		a.maybeScheduleAsyncTurnComplete(AgentEvent{
			Type: streams.EventTypeToolUpdate, SessionID: "session", ToolCallID: "launch",
		})
		a.maybeScheduleAsyncTurnComplete(AgentEvent{
			Type: streams.EventTypeToolCall, SessionID: "session", ToolCallID: "check",
			ToolStatus: toolStatusInProgress,
		})
		a.maybeScheduleAsyncTurnComplete(AgentEvent{
			Type: streams.EventTypeToolUpdate, SessionID: "session", ToolCallID: "check",
			ToolStatus: toolStatusComplete,
		})

		_, completed := drainAdapterEventsWithoutComplete(t, a, 50*time.Millisecond)
		if completed != 1 {
			t.Fatalf("synthetic completions = %d, want exactly 1", completed)
		}
	})
}

// TestAsyncTurnComplete_StatuslessToolUpdateAloneStartsNoTurn pins that a
// status-less update is not turn content: with no other agent-started activity
// it must not synthesize a completion.
func TestAsyncTurnComplete_StatuslessToolUpdateAloneStartsNoTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		setAsyncTurnCompleteIdleForTest(t, 10*time.Millisecond)
		a := newTestAdapter()
		defer func() { _ = a.Close() }()

		a.maybeScheduleAsyncTurnComplete(AgentEvent{
			Type: streams.EventTypeToolUpdate, SessionID: "session", ToolCallID: "launch",
		})

		if _, completed := drainAdapterEventsWithoutComplete(t, a, 50*time.Millisecond); completed != 0 {
			t.Fatalf("synthetic completions = %d, want 0", completed)
		}
	})
}

// TestAsyncTurnComplete_StatuslessUpdateKeepsForegroundToolActive pins that a
// status-less update cannot retire a tool that still holds the turn open.
func TestAsyncTurnComplete_StatuslessUpdateKeepsForegroundToolActive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		setAsyncTurnCompleteIdleForTest(t, 10*time.Millisecond)
		a := newTestAdapter()
		defer func() { _ = a.Close() }()

		a.maybeScheduleAsyncTurnComplete(AgentEvent{
			Type: streams.EventTypeToolCall, SessionID: "session", ToolCallID: "foreground",
			ToolStatus: toolStatusInProgress,
		})
		a.maybeScheduleAsyncTurnComplete(AgentEvent{
			Type: streams.EventTypeToolUpdate, SessionID: "session", ToolCallID: "foreground",
		})

		if _, completed := drainAdapterEventsWithoutComplete(t, a, 50*time.Millisecond); completed != 0 {
			t.Fatalf("synthetic completions = %d, want 0 while the tool has no terminal status", completed)
		}
	})
}

// TestAsyncTurnComplete_ProviderBoundaryClosesTurnWithUnterminatedTool covers
// the provider's explicit end-of-turn boundary: even a tool that never reported
// a terminal status must not keep an agent-started turn open past it.
func TestAsyncTurnComplete_ProviderBoundaryClosesTurnWithUnterminatedTool(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		setAsyncTurnCompleteIdleForTest(t, 10*time.Millisecond)
		a := newTestAdapter()
		defer func() { _ = a.Close() }()

		a.maybeScheduleAsyncTurnComplete(AgentEvent{
			Type: streams.EventTypeToolCall, SessionID: "session", ToolCallID: "foreground",
			ToolStatus: toolStatusInProgress,
		})
		a.handleACPUpdate(makeNotification("session", acp.SessionUpdate{
			UsageUpdate: &acp.SessionUsageUpdate{
				Size: 1_000_000,
				Used: 25_000,
				Meta: map[string]any{
					"_claude/origin": map[string]any{"kind": "task-notification"},
				},
			},
		}), 0)

		if _, completed := drainAdapterEventsWithoutComplete(t, a, 50*time.Millisecond); completed != 1 {
			t.Fatalf("synthetic completions = %d, want exactly 1 after the provider boundary", completed)
		}
	})
}

// TestAsyncTurnFinalizer_StatuslessToolUpdateDoesNotScheduleTurn pins that a
// status-less update never creates or extends an agent-started turn, even
// though it still counts as prompt content for turn attribution.
func TestAsyncTurnFinalizer_StatuslessToolUpdateDoesNotScheduleTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		setAsyncTurnCompleteIdleForTest(t, 10*time.Millisecond)
		a := newTestAdapter()
		defer func() { _ = a.Close() }()

		a.maybeScheduleAsyncTurnComplete(AgentEvent{
			Type: streams.EventTypeToolUpdate, SessionID: "session", ToolCallID: "launch",
		})

		a.asyncTurnMu.Lock()
		finalizers := len(a.asyncTurnFinalizers)
		a.asyncTurnMu.Unlock()
		if finalizers != 0 {
			t.Fatalf("status-less update created %d async turn finalizer(s)", finalizers)
		}
		if _, completed := drainAdapterEventsWithoutComplete(t, a, 50*time.Millisecond); completed != 0 {
			t.Fatalf("synthetic completions = %d, want 0", completed)
		}
	})
}

// TestHandleACPUpdate_StatuslessToolUpdateKeepsPromptGeneration pins that the
// finalizer's exclusion does not strip prompt ownership from the frame: the
// same status-less update still belongs to the live prompt turn.
func TestHandleACPUpdate_StatuslessToolUpdateKeepsPromptGeneration(t *testing.T) {
	a := newTestAdapter()
	t.Cleanup(func() { _ = a.Close() })
	a.mu.Lock()
	_, turn := a.registerPromptTurn(context.Background(), 42)
	a.mu.Unlock()
	t.Cleanup(func() { a.clearPromptTurn(turn) })

	a.handleACPUpdate(makeNotification("session", acp.SessionUpdate{
		ToolCallUpdate: &acp.SessionToolCallUpdate{ToolCallId: "launch"},
	}), 42)

	var update *AgentEvent
	for _, event := range drainEvents(a) {
		if event.Type == streams.EventTypeToolUpdate {
			eventCopy := event
			update = &eventCopy
			break
		}
	}
	if update == nil {
		t.Fatal("expected the status-less tool update to be delivered")
	}
	if update.PromptGeneration != 42 {
		t.Fatalf("prompt generation = %d, want 42", update.PromptGeneration)
	}
}

// TestAsyncTurnComplete_RetiredShellOutputDoesNotSynthesizeCompletion pins
// that late output for a cancelled/retired tool call reaches history but
// cannot start an agent-started turn finalizer or complete a successor.
func TestAsyncTurnComplete_RetiredShellOutputDoesNotSynthesizeCompletion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		setAsyncTurnCompleteIdleForTest(t, 10*time.Millisecond)
		a := newTestAdapter()
		defer func() { _ = a.Close() }()
		a.mu.Lock()
		a.sessionID = "session"
		a.activeToolCalls["shell-1"] = streams.NewShellExec("sleep 600", "/tmp", "", 0, false)
		a.mu.Unlock()

		a.cancelPromptEndToolCalls("session")
		for range drainEvents(a) {
		}

		inProgress := acp.ToolCallStatus("in_progress")
		completed := acp.ToolCallStatus("completed")
		a.handleACPUpdate(makeNotification("session", acp.SessionUpdate{
			ToolCallUpdate: &acp.SessionToolCallUpdate{ToolCallId: "shell-1", Status: &inProgress},
		}), 7)
		a.handleACPUpdate(makeNotification("session", acp.SessionUpdate{
			ToolCallUpdate: &acp.SessionToolCallUpdate{ToolCallId: "shell-1", Status: &completed},
		}), 7)

		events := drainEvents(a)
		updates := 0
		for _, event := range events {
			if event.Type == streams.EventTypeToolUpdate && event.ToolCallID == "shell-1" {
				updates++
				if event.PromptGeneration != 0 {
					t.Fatalf("retired shell update acquired successor generation %d", event.PromptGeneration)
				}
			}
		}
		if updates != 2 {
			t.Fatalf("late retired shell updates delivered = %d, want history updates retained", updates)
		}
		if _, completed := drainAdapterEventsWithoutComplete(t, a, 50*time.Millisecond); completed != 0 {
			t.Fatalf("retired shell output synthesized %d completion(s)", completed)
		}
		a.asyncTurnMu.Lock()
		finalizers := len(a.asyncTurnFinalizers)
		a.asyncTurnMu.Unlock()
		if finalizers != 0 {
			t.Fatalf("retired shell output created %d finalizer(s)", finalizers)
		}
	})
}

// TestHandleACPUpdate_FreshUntrackedActiveToolRetainsGenerationAndFinalizer
// pins that an untracked first-seen active update is genuine activity unless
// the adapter has positive evidence that this exact call was retired.
func TestHandleACPUpdate_FreshUntrackedActiveToolRetainsGenerationAndFinalizer(t *testing.T) {
	for _, gen := range []uint64{0, 37} {
		a := newTestAdapter()
		a.mu.Lock()
		a.sessionID = "session"
		a.mu.Unlock()
		status := acp.ToolCallStatus("in_progress")
		a.handleACPUpdate(makeNotification("session", acp.SessionUpdate{
			ToolCallUpdate: &acp.SessionToolCallUpdate{
				ToolCallId: "fresh-never-cancelled", Status: &status,
			},
		}), gen)

		events := drainEvents(a)
		found := false
		for _, event := range events {
			if event.Type != streams.EventTypeToolUpdate {
				continue
			}
			found = true
			if event.SettledToolUpdate {
				t.Fatalf("gen=%d: fresh untracked active update was marked settled", gen)
			}
			if event.PromptGeneration != gen {
				t.Fatalf("gen=%d: fresh untracked update generation = %d", gen, event.PromptGeneration)
			}
		}
		if !found {
			t.Fatalf("gen=%d: fresh untracked active update emitted no tool update", gen)
		}
		if gen == 0 {
			a.asyncTurnMu.Lock()
			finalizer := a.asyncTurnFinalizers["session"]
			tracked := finalizer != nil
			if tracked {
				_, tracked = finalizer.activeTools["fresh-never-cancelled"]
			}
			a.asyncTurnMu.Unlock()
			if !tracked {
				t.Fatal("gen=0: fresh untracked active update did not retain its finalizer/tool")
			}
		}
		if err := a.Close(); err != nil {
			t.Fatalf("gen=%d: close adapter: %v", gen, err)
		}
	}
}

// TestHandleACPUpdate_RetiredToolEvidenceIsBindingScopedAndClearedOnReuse pins
// that positive retirement evidence only applies to the native generation that
// retired the call, and a new initial tool call clears it for ID reuse.
func TestHandleACPUpdate_RetiredToolEvidenceIsBindingScopedAndClearedOnReuse(t *testing.T) {
	const sessionID = "session"
	inProgress := acp.ToolCallStatus("in_progress")

	a := newTestAdapter()
	a.mu.Lock()
	a.sessionID = sessionID
	a.nativeGeneration = 4
	a.activeToolCalls["shell-1"] = streams.NewShellExec("sleep 600", "/tmp", "", 0, false)
	a.mu.Unlock()
	a.cancelPromptEndToolCalls(sessionID)
	for range drainEvents(a) {
	}

	a.handleACPUpdate(makeNotification(sessionID, acp.SessionUpdate{
		ToolCallUpdate: &acp.SessionToolCallUpdate{ToolCallId: "shell-1", Status: &inProgress},
	}), 9)
	late := drainEvents(a)
	settledUpdates := 0
	for _, event := range late {
		if event.Type != streams.EventTypeToolUpdate || event.ToolCallID != "shell-1" {
			continue
		}
		if !event.SettledToolUpdate {
			t.Fatal("retired call update in the retiring binding was not marked settled")
		}
		if event.PromptGeneration != 0 {
			t.Fatalf("retired call update acquired generation %d", event.PromptGeneration)
		}
		settledUpdates++
	}
	if settledUpdates != 1 {
		t.Fatalf("retired binding updates = %d, want 1", settledUpdates)
	}

	a.mu.Lock()
	a.advanceNativeGenerationLocked("successor")
	a.sessionID = "successor"
	a.mu.Unlock()
	a.handleACPUpdate(makeNotification("successor", acp.SessionUpdate{
		ToolCallUpdate: &acp.SessionToolCallUpdate{ToolCallId: "shell-1", Status: &inProgress},
	}), 5)
	successorEvents := drainEvents(a)
	successorUpdates := 0
	for _, event := range successorEvents {
		if event.Type != streams.EventTypeToolUpdate || event.ToolCallID != "shell-1" {
			continue
		}
		successorUpdates++
		if event.SettledToolUpdate {
			t.Fatal("retirement evidence leaked into a successor native generation")
		}
		if event.PromptGeneration != 5 {
			t.Fatalf("successor fresh update generation = %d, want 5", event.PromptGeneration)
		}
	}
	if successorUpdates != 1 {
		t.Fatalf("successor updates = %d, want 1", successorUpdates)
	}
	if err := a.Close(); err != nil {
		t.Fatalf("close first adapter: %v", err)
	}

	b := newTestAdapter()
	b.mu.Lock()
	b.sessionID = sessionID
	b.activeToolCalls["shell-1"] = streams.NewShellExec("sleep 600", "/tmp", "", 0, false)
	b.mu.Unlock()
	b.cancelPromptEndToolCalls(sessionID)
	for range drainEvents(b) {
	}
	b.handleACPUpdate(makeNotification(sessionID, acp.SessionUpdate{
		ToolCall: &acp.SessionUpdateToolCall{
			ToolCallId: "shell-1",
			Title:      "sleep",
			Kind:       acp.ToolKindExecute,
			Status:     inProgress,
		},
	}), 0)
	for range drainEvents(b) {
	}
	b.handleACPUpdate(makeNotification(sessionID, acp.SessionUpdate{
		ToolCallUpdate: &acp.SessionToolCallUpdate{ToolCallId: "shell-1", Status: &inProgress},
	}), 0)
	reusedEvents := drainEvents(b)
	reusedUpdates := 0
	for _, event := range reusedEvents {
		if event.Type != streams.EventTypeToolUpdate || event.ToolCallID != "shell-1" {
			continue
		}
		reusedUpdates++
		if event.SettledToolUpdate {
			t.Fatal("reused local tool ID inherited stale retirement evidence")
		}
	}
	if reusedUpdates != 1 {
		t.Fatalf("reused local ID updates = %d, want 1", reusedUpdates)
	}
	b.asyncTurnMu.Lock()
	reusedFinalizer := b.asyncTurnFinalizers[sessionID]
	_, reusedTracked := reusedFinalizer.activeTools["shell-1"]
	b.asyncTurnMu.Unlock()
	if !reusedTracked {
		t.Fatal("reused local tool ID was not tracked as active")
	}
	if err := b.Close(); err != nil {
		t.Fatalf("close second adapter: %v", err)
	}
}

func TestHandleACPUpdate_StatuslessMetadataDoesNotReactivateCompletedTool(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		setAsyncTurnCompleteIdleForTest(t, 10*time.Millisecond)
		a := newTestAdapter()
		defer func() { _ = a.Close() }()

		a.handleACPUpdate(makeNotification("session", acp.SessionUpdate{
			ToolCall: &acp.SessionUpdateToolCall{
				ToolCallId: "tool",
				Title:      "Read",
				Kind:       acp.ToolKind("read"),
				Status:     acp.ToolCallStatus("in_progress"),
			},
		}), 0)
		completed := acp.ToolCallStatus("completed")
		a.handleACPUpdate(makeNotification("session", acp.SessionUpdate{
			ToolCallUpdate: &acp.SessionToolCallUpdate{ToolCallId: "tool", Status: &completed},
		}), 0)
		title := "Read package metadata"
		a.handleACPUpdate(makeNotification("session", acp.SessionUpdate{
			ToolCallUpdate: &acp.SessionToolCallUpdate{ToolCallId: "tool", Title: &title},
		}), 0)

		a.asyncTurnMu.Lock()
		active := len(a.asyncTurnFinalizers["session"].activeTools)
		a.asyncTurnMu.Unlock()
		if active != 0 {
			t.Fatalf("status-less metadata reactivated %d completed tool(s)", active)
		}
		if _, completed := drainAdapterEventsWithoutComplete(t, a, 50*time.Millisecond); completed != 1 {
			t.Fatalf("synthetic completions = %d, want exactly 1", completed)
		}
	})
}

func claudeNotificationBoundary(sessionID string) acp.SessionNotification {
	return makeNotification(sessionID, acp.SessionUpdate{
		UsageUpdate: &acp.SessionUsageUpdate{
			Size: 1_000_000,
			Used: 25_000,
			Meta: map[string]any{
				"_claude/origin": map[string]any{"kind": "task-notification"},
			},
		},
	})
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.8
func TestAsyncTurnComplete_ClaudeNotification(t *testing.T) {
	t.Run("denied tools and trailing task-notification boundary complete once", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			setAsyncTurnCompleteIdleForTest(t, 10*time.Millisecond)
			a := newTestAdapter()
			defer func() { _ = a.Close() }()

			for _, toolID := range []string{"bash-denied", "read-denied", "schedule-wakeup"} {
				a.maybeScheduleAsyncTurnComplete(AgentEvent{
					Type: streams.EventTypeToolCall, SessionID: "session",
					ToolCallID: toolID, ToolStatus: toolStatusInProgress,
				})
			}
			a.maybeScheduleAsyncTurnComplete(AgentEvent{
				Type: streams.EventTypeToolUpdate, SessionID: "session",
				ToolCallID: "schedule-wakeup", ToolStatus: toolStatusCancelled,
			})
			a.maybeScheduleAsyncTurnComplete(AgentEvent{
				Type: streams.EventTypeMessageChunk, SessionID: "session", Text: "final reply",
			})
			if _, completed := drainAdapterEventsWithoutComplete(t, a, 30*time.Millisecond); completed != 0 {
				t.Fatalf("completed without a provider boundary while denied tools were active: %d", completed)
			}

			a.handleACPUpdate(claudeNotificationBoundary("session"), 0)
			if _, completed := drainAdapterEventsWithoutComplete(t, a, 30*time.Millisecond); completed != 1 {
				t.Fatalf("synthetic completions after task-notification boundary = %d, want 1", completed)
			}
			if _, completed := drainAdapterEventsWithoutComplete(t, a, 50*time.Millisecond); completed != 0 {
				t.Fatalf("duplicate synthetic completion after idle = %d", completed)
			}
		})
	})

	t.Run("idle completion without a boundary emits once", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			setAsyncTurnCompleteIdleForTest(t, 10*time.Millisecond)
			a := newTestAdapter()
			defer func() { _ = a.Close() }()

			a.maybeScheduleAsyncTurnComplete(AgentEvent{
				Type: streams.EventTypeMessageChunk, SessionID: "session", Text: "final reply",
			})
			if _, completed := drainAdapterEventsWithoutComplete(t, a, 30*time.Millisecond); completed != 1 {
				t.Fatalf("synthetic completions without active tools = %d, want 1", completed)
			}
			if _, completed := drainAdapterEventsWithoutComplete(t, a, 50*time.Millisecond); completed != 0 {
				t.Fatalf("duplicate synthetic completion after idle = %d", completed)
			}
		})
	})

	t.Run("cancelled synthetic wakeup rechecks once at the next idle deadline", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			setAsyncTurnCompleteIdleForTest(t, 10*time.Millisecond)
			a := newTestAdapter()
			defer func() { _ = a.Close() }()
			_, turn := a.registerPromptTurn(context.Background(), 0)

			a.maybeScheduleAsyncTurnComplete(AgentEvent{
				Type: streams.EventTypeMessageChunk, SessionID: "session", Text: "final reply",
			})
			if _, completed := drainAdapterEventsWithoutComplete(t, a, 15*time.Millisecond); completed != 0 {
				t.Fatalf("completion fired while the synthetic prompt was active: %d", completed)
			}
			a.clearPromptTurn(turn)
			if _, completed := drainAdapterEventsWithoutComplete(t, a, 15*time.Millisecond); completed != 1 {
				t.Fatalf("bounded recheck completions = %d, want 1", completed)
			}
			if _, completed := drainAdapterEventsWithoutComplete(t, a, 40*time.Millisecond); completed != 0 {
				t.Fatalf("recheck emitted more than once: %d", completed)
			}
		})
	})

	t.Run("a superseded recheck is discarded", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			setAsyncTurnCompleteIdleForTest(t, 10*time.Millisecond)
			a := newTestAdapter()
			defer func() { _ = a.Close() }()
			_, turn := a.registerPromptTurn(context.Background(), 0)

			a.maybeScheduleAsyncTurnComplete(AgentEvent{
				Type: streams.EventTypeMessageChunk, SessionID: "session", Text: "first reply",
			})
			if _, completed := drainAdapterEventsWithoutComplete(t, a, 15*time.Millisecond); completed != 0 {
				t.Fatalf("completion fired while the synthetic prompt was active: %d", completed)
			}
			a.clearPromptTurn(turn)
			a.maybeScheduleAsyncTurnComplete(AgentEvent{
				Type: streams.EventTypeMessageChunk, SessionID: "session", Text: "trailing reply",
			})
			if _, completed := drainAdapterEventsWithoutComplete(t, a, 30*time.Millisecond); completed != 1 {
				t.Fatalf("superseding timer completions = %d, want 1", completed)
			}
		})
	})

	t.Run("numbered prompt is never closed and teardown cancels the recheck", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			setAsyncTurnCompleteIdleForTest(t, 10*time.Millisecond)
			a := newTestAdapter()
			defer func() { _ = a.Close() }()

			_, numbered := a.registerPromptTurn(context.Background(), 7)
			a.maybeScheduleAsyncTurnComplete(AgentEvent{
				Type: streams.EventTypeMessageChunk, SessionID: "session", Text: "late unowned chunk",
			})
			if _, completed := drainAdapterEventsWithoutComplete(t, a, 50*time.Millisecond); completed != 0 {
				t.Fatalf("generation-zero completion closed a numbered prompt: %d", completed)
			}
			a.clearPromptTurn(numbered)

			_, synthetic := a.registerPromptTurn(context.Background(), 0)
			a.maybeScheduleAsyncTurnComplete(AgentEvent{
				Type: streams.EventTypeMessageChunk, SessionID: "session", Text: "cancelled wakeup reply",
			})
			if _, completed := drainAdapterEventsWithoutComplete(t, a, 15*time.Millisecond); completed != 0 {
				t.Fatalf("first finalizer callback emitted while wakeup prompt was active: %d", completed)
			}
			a.clearPromptTurn(synthetic)
			a.cancelAsyncTurnComplete("session")
			if _, completed := drainAdapterEventsWithoutComplete(t, a, 40*time.Millisecond); completed != 0 {
				t.Fatalf("cancelled recheck emitted completion: %d", completed)
			}
		})
	})
}
