package acp

import (
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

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
			text:    copilotManagedPluginsPreparedWarning,
			id:      "reply-1",
		},
		{
			name:    "other agent",
			agentID: "claude-acp",
			session: "session-1",
			text:    copilotManagedPluginsPreparedWarning,
		},
		{
			name:    "unbound session",
			agentID: copilotAgentID,
			session: "session-other",
			text:    copilotManagedPluginsPreparedWarning,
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
