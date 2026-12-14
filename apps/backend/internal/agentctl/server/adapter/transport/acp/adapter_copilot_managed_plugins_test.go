package acp

import (
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
)

const copilotPreparedWarningPrefix = "Warning: Some plugins required by your organization admin could not be prepared"

func TestCopilotManagedPluginsWarning(t *testing.T) {
	a := newTestAdapterForAgent(copilotAgentID)
	t.Cleanup(func() { _ = a.Close() })
	a.mu.Lock()
	a.sessionID = "session-1"
	a.mu.Unlock()

	events := replayCopilotFixture(t, a, "copilot-managed-plugins-warning.jsonl")
	if len(events) != 2 {
		t.Fatalf("replayed warnings emitted %d events, want two warnings: %+v", len(events), events)
	}
	for _, event := range events {
		if event.Type != streams.EventTypeCopilotManagedPluginsWarning {
			t.Fatalf("warning event = %+v, want %q", event, streams.EventTypeCopilotManagedPluginsWarning)
		}
		if event.Text != "" || event.PromptGeneration != 0 {
			t.Fatalf("warning event carried assistant identity: %+v", event)
		}
		if got := event.Data[streams.AgentEventDataCopilotManagedPluginsWarning]; got != streams.CopilotManagedPluginsWarningType {
			t.Fatalf("warning kind = %#v, want %q", got, streams.CopilotManagedPluginsWarningType)
		}
	}

	prefixed := "Managed plugin policy could not be applied. " + copilotManagedPluginsCheckedWarning
	a.handleACPUpdate(makeNotification("session-1", warningChunkText(prefixed)), 3)
	prefixedEvents := drainEvents(a)
	if len(prefixedEvents) != 1 || prefixedEvents[0].Type != streams.EventTypeCopilotManagedPluginsWarning {
		t.Fatalf("prefixed warning event = %+v, want the warning path", prefixedEvents)
	}

	for _, tc := range []struct {
		name    string
		agentID string
		session string
		text    string
		id      string
	}{
		{
			name:    "message ID",
			agentID: copilotAgentID,
			session: "session-1",
			text:    copilotPreparedWarningPrefix,
			id:      "reply-1",
		},
		{
			name:    "other agent",
			agentID: "claude-acp",
			session: "session-1",
			text:    copilotPreparedWarningPrefix,
		},
		{
			name:    "unbound session",
			agentID: copilotAgentID,
			session: "session-other",
			text:    copilotPreparedWarningPrefix,
		},
		{
			name:    "unrecognized warning",
			agentID: copilotAgentID,
			session: "session-1",
			text:    "Warning: Managed plugin policy could not be applied. Try again later.",
		},
		{
			name:    "different marketplace failure shape",
			agentID: copilotAgentID,
			session: "session-1",
			text:    copilotManagedPluginsPreparedWarning + "\nsomething else happened",
		},
		{
			name:    "warning followed by assistant text",
			agentID: copilotAgentID,
			session: "session-1",
			text: copilotManagedPluginsPreparedWarning +
				"\n\nCould not reach the marketplace remote https://plugins.example.invalid/catalog.json: connection refused" +
				"\nHere is the implementation.",
		},
		{
			name:    "warning followed by blocking failure",
			agentID: copilotAgentID,
			session: "session-1",
			text: copilotManagedPluginsPreparedWarning +
				"\n\nCould not reach the marketplace remote https://plugins.example.invalid/catalog.json: connection refused" +
				"\nError: Required plugin unavailable.",
		},
		{
			name:    "prefix inside assistant text",
			agentID: copilotAgentID,
			session: "session-1",
			text:    "Copilot reported: " + copilotPreparedWarningPrefix,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agent := newTestAdapterForAgent(tc.agentID)
			t.Cleanup(func() { _ = agent.Close() })
			agent.mu.Lock()
			agent.sessionID = "session-1"
			agent.mu.Unlock()
			update := warningChunkText(tc.text)
			if tc.id != "" {
				update.AgentMessageChunk.MessageId = acpsdk.Ptr(acpsdk.MessageId(tc.id))
			}
			agent.handleACPUpdate(makeNotification(tc.session, update), 3)
			got := drainEvents(agent)
			if len(got) != 1 || got[0].Type != streams.EventTypeMessageChunk || got[0].Text != tc.text {
				t.Fatalf("event = %+v, want one ordinary message chunk", got)
			}
		})
	}
}

// @covers AC-AGENTS-ACP-SESSION-EVENTS-008.1
// @covers AC-AGENTS-ACP-SESSION-EVENTS-008.3
func TestCopilotManagedPluginsWarningPreparedPrefix(t *testing.T) {
	for _, tt := range []struct {
		name   string
		detail string
	}{
		{name: "prefix only"},
		{name: "inline details", detail: ". Continuing with the current setup. Refresh timed out."},
		{name: "multiline details", detail: ". Continuing with the current setup.\nRefresh timed out.\nRetry scheduled."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			adapter := newTestAdapterForAgent(copilotAgentID)
			t.Cleanup(func() { _ = adapter.Close() })
			adapter.mu.Lock()
			adapter.sessionID = "session-1"
			adapter.mu.Unlock()

			text := copilotPreparedWarningPrefix + tt.detail
			adapter.handleACPUpdate(makeNotification("session-1", warningChunkText(text)), 0)
			events := drainEvents(adapter)
			if len(events) != 1 {
				t.Fatalf("got %d events, want one managed plugin warning event", len(events))
			}
			if got := events[0].Type; got != streams.EventTypeCopilotManagedPluginsWarning {
				t.Fatalf("got %q, want %q", got, streams.EventTypeCopilotManagedPluginsWarning)
			}
		})
	}
}

func TestCopilotManagedPluginsWarningLoadReplayIsSuppressed(t *testing.T) {
	a := newTestAdapterForAgent(copilotAgentID)
	t.Cleanup(func() { _ = a.Close() })
	a.mu.Lock()
	a.sessionID = "session-1"
	a.loadingSessionID = "session-1"
	a.isLoadingSession = true
	a.mu.Unlock()

	events := replayCopilotFixture(t, a, "copilot-managed-plugins-warning.jsonl")
	if len(events) != 0 {
		t.Fatalf("load replay emitted %d warning events, want zero", len(events))
	}
}
