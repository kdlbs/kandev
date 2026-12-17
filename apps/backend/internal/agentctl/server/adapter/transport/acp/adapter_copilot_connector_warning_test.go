package acp

import (
	"encoding/json"
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const (
	testConnectorWarningType    = "managed_connectors_unavailable"
	testConnectorWarningMessage = "Connected Connectors could not be loaded; existing local and self-hosted MCP servers remain available."
)

func copilotConnectorWarningParams(t *testing.T, sessionID string) json.RawMessage {
	t.Helper()
	return copilotSkillBudgetWarningParams(t, sessionID, testConnectorWarningType,
		testConnectorWarningMessage, nil)
}

func connectorEcho() acpsdk.SessionUpdate {
	return warningChunkText("Warning: " + testConnectorWarningMessage)
}

func connectorNoticeEvents(events []AgentEvent) []AgentEvent {
	var notices []AgentEvent
	for _, event := range events {
		if event.Type == streams.EventTypeSessionNotice && event.SessionNotice != nil &&
			event.SessionNotice.Title == testConnectorWarningMessage {
			notices = append(notices, event)
		}
	}
	return notices
}

func warningNoticeEvents(events []AgentEvent) []AgentEvent {
	var notices []AgentEvent
	for _, event := range events {
		if event.Type == streams.EventTypeSessionNotice && event.SessionNotice != nil {
			notices = append(notices, event)
		}
	}
	return notices
}

// TestObservedCopilotConnectorWarningPair replays the startup pair captured in
// issue #5878: a root managed_connectors_unavailable warning immediately
// followed by its ID-less text echo, both before session/new returns.
func TestObservedCopilotConnectorWarningPair(t *testing.T) {
	a := newCopilotSkillBudgetTestAdapter(t, true)
	a.mu.Lock()
	a.bindingCopilotNative = true
	a.sessionCreationPending = true
	a.mu.Unlock()

	a.handleCopilotNativeWork(decodeTestSkillBudgetWarning(t,
		copilotConnectorWarningParams(t, testNativeWarningID)))
	a.handleACPUpdate(makeNotification(testNativeWarningID, connectorEcho()), 0)
	if got := drainEvents(a); len(got) != 0 {
		t.Fatalf("startup pair emitted before binding = %+v, want none", got)
	}
	if !a.installNativeBindingBarrier(testNativeWarningID, false, false) {
		t.Fatal("binding barrier failed")
	}
	startup := drainEvents(a)
	if len(startup) != 1 || startup[0].Type != streams.EventTypeSessionNotice {
		t.Fatalf("startup events = %+v, want one session notice", startup)
	}
	notice := startup[0].SessionNotice
	if notice == nil || notice.Title != testConnectorWarningMessage || notice.Condition != "" {
		t.Fatalf("startup notice = %+v, want the original title and no condition", notice)
	}
	if len(messageChunkEvents(startup)) != 0 {
		t.Fatalf("startup pair emitted assistant chunks: %+v", startup)
	}

	// Two live occurrences keep their own notices and consume one echo each.
	for attempt := 1; attempt <= 2; attempt++ {
		a.handleCopilotNativeWork(decodeTestSkillBudgetWarning(t,
			copilotConnectorWarningParams(t, testNativeWarningID)))
		a.handleACPUpdate(makeNotification(testNativeWarningID, connectorEcho()), 0)
		events := drainEvents(a)
		if len(connectorNoticeEvents(events)) != 1 {
			t.Fatalf("live pair %d events = %+v, want one warning", attempt, events)
		}
		if len(messageChunkEvents(events)) != 0 {
			t.Fatalf("live pair %d emitted assistant chunks: %+v", attempt, events)
		}
	}
}

func TestCopilotConnectorWarningPairBoundaries(t *testing.T) {
	t.Run("text alone remains an assistant chunk", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.sessionID = testNativeWarningID
		a.mu.Unlock()
		a.handleACPUpdate(makeNotification(testNativeWarningID, connectorEcho()), 0)
		events := drainEvents(a)
		if len(connectorNoticeEvents(events)) != 0 || len(messageChunkEvents(events)) != 1 {
			t.Fatalf("text-only events = %+v, want one ordinary chunk", events)
		}
	})

	t.Run("native warning without echo still publishes", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.sessionID = testNativeWarningID
		a.mu.Unlock()
		a.handleCopilotNativeWork(decodeTestSkillBudgetWarning(t,
			copilotConnectorWarningParams(t, testNativeWarningID)))
		events := drainEvents(a)
		if len(connectorNoticeEvents(events)) != 1 || len(messageChunkEvents(events)) != 0 {
			t.Fatalf("native-only events = %+v, want one warning", events)
		}
		a.handleACPUpdate(makeNotification(testNativeWarningID,
			acpsdk.UpdateAgentMessageText("ordinary reply")), 0)
		events = drainEvents(a)
		if len(messageChunkEvents(events)) != 1 {
			t.Fatalf("later ordinary chunk events = %+v", events)
		}
	})

	t.Run("unrelated generic warning with the same text does not arm the matcher", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.sessionID = testNativeWarningID
		a.mu.Unlock()
		warning := decodeTestSkillBudgetWarning(t, copilotSkillBudgetWarningParams(t,
			testNativeWarningID, "mcp", testConnectorWarningMessage, nil))
		a.handleCopilotNativeWork(warning)
		a.handleACPUpdate(makeNotification(testNativeWarningID, connectorEcho()), 0)
		events := drainEvents(a)
		if len(connectorNoticeEvents(events)) != 1 || len(messageChunkEvents(events)) != 1 {
			t.Fatalf("unrelated warning events = %+v, want one warning and one chunk", events)
		}
	})

	t.Run("different session echo stays ordinary", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.sessionID = testNativeWarningID
		a.mu.Unlock()
		a.handleCopilotNativeWork(decodeTestSkillBudgetWarning(t,
			copilotConnectorWarningParams(t, testNativeWarningID)))
		drainEvents(a)
		a.handleACPUpdate(makeNotification("other-session", connectorEcho()), 0)
		events := drainEvents(a)
		if len(messageChunkEvents(events)) != 1 {
			t.Fatalf("different-session echo events = %+v, want one ordinary chunk", events)
		}
	})

	t.Run("message ID present stays ordinary", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.sessionID = testNativeWarningID
		a.mu.Unlock()
		a.handleCopilotNativeWork(decodeTestSkillBudgetWarning(t,
			copilotConnectorWarningParams(t, testNativeWarningID)))
		drainEvents(a)
		echo := connectorEcho()
		messageID := acpsdk.MessageId("connector-warning-message")
		echo.AgentMessageChunk.MessageId = &messageID
		a.handleACPUpdate(makeNotification(testNativeWarningID, echo), 0)
		events := drainEvents(a)
		if len(messageChunkEvents(events)) != 1 {
			t.Fatalf("identified echo events = %+v, want one ordinary chunk", events)
		}
	})

	t.Run("intervening native notification clears the candidate", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.sessionID = testNativeWarningID
		a.mu.Unlock()
		a.handleCopilotNativeWork(decodeTestSkillBudgetWarning(t,
			copilotConnectorWarningParams(t, testNativeWarningID)))
		a.handleCopilotNativeWork(decodeTestCopilotEvent(t, copilotUsageParams(t, nil, 10, 100)))
		drainEvents(a)
		a.handleACPUpdate(makeNotification(testNativeWarningID, connectorEcho()), 0)
		events := drainEvents(a)
		if len(messageChunkEvents(events)) != 1 {
			t.Fatalf("echo after intervening event must stay ordinary: %+v", events)
		}
	})

	t.Run("second echo copy stays ordinary", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.sessionID = testNativeWarningID
		a.mu.Unlock()
		a.handleCopilotNativeWork(decodeTestSkillBudgetWarning(t,
			copilotConnectorWarningParams(t, testNativeWarningID)))
		a.handleACPUpdate(makeNotification(testNativeWarningID, connectorEcho()), 0)
		drainEvents(a)
		a.handleACPUpdate(makeNotification(testNativeWarningID, connectorEcho()), 0)
		events := drainEvents(a)
		if len(messageChunkEvents(events)) != 1 {
			t.Fatalf("second echo events = %+v, want one ordinary chunk", events)
		}
	})

	t.Run("exact echo keeps provider whitespace", func(t *testing.T) {
		const spacedMessage = "  Connected Connectors could not be loaded.  "
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.sessionID = testNativeWarningID
		a.mu.Unlock()
		a.handleCopilotNativeWork(decodeTestSkillBudgetWarning(t, copilotSkillBudgetWarningParams(t,
			testNativeWarningID, testConnectorWarningType, spacedMessage, nil)))
		a.handleACPUpdate(makeNotification(testNativeWarningID,
			warningChunkText("Warning: "+spacedMessage)), 0)
		events := drainEvents(a)
		if len(warningNoticeEvents(events)) != 1 || len(messageChunkEvents(events)) != 0 {
			t.Fatalf("exact whitespace echo events = %+v, want one warning and no chunk", events)
		}
	})

	t.Run("load replay drops warnings and echoes", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.sessionID = testNativeWarningID
		a.loadingSessionID = testNativeWarningID
		a.isLoadingSession = true
		a.mu.Unlock()
		a.handleCopilotNativeWork(decodeTestSkillBudgetWarning(t,
			copilotConnectorWarningParams(t, testNativeWarningID)))
		a.handleACPUpdate(makeNotification(testNativeWarningID, connectorEcho()), 0)
		if events := drainEvents(a); len(events) != 0 {
			t.Fatalf("load replay events = %+v, want none", events)
		}
	})
}
