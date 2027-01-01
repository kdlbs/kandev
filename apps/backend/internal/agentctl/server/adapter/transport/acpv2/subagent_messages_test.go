package acpv2

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestSubagentSessionMessagesCarryPromptAndResult(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.initialize()
	fixture.adapter.cfg.AgentID = claudeShellAgentID
	fixture.newSession(fixtureSession)

	message := func(envelope, sender, recipient, text string) {
		fixture.update(envelope, map[string]any{
			"sessionUpdate":      "session_message",
			"messageId":          "message-" + text,
			"senderSessionId":    sender,
			"recipientSessionId": recipient,
			"content":            []map[string]any{{"type": "text", "text": text}},
		})
	}
	state := func(value string) {
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "subagent_update",
			"sessionId":     "child-1",
			"title":         "Inspect files",
			"description":   "general-purpose",
			"state":         map[string]any{"state": value},
		})
	}

	state("running")
	started := fixture.event(streams.EventTypeToolCall).NormalizedPayload.SubagentTask()
	require.Empty(t, started.SubagentType)

	message(fixtureSession, fixtureSession, "child-1", "Read the files")
	prompted := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.SubagentTask()
	require.Equal(t, "Read the files", prompted.Prompt)
	require.Equal(t, "general-purpose", prompted.SubagentType)

	message(fixtureSession, "child-1", fixtureSession, "One problem found")
	reported := fixture.event(streams.EventTypeToolUpdate)
	require.Equal(t, "One problem found", reported.NormalizedPayload.SubagentTask().ResultText)

	state("idle")
	idle := fixture.event(streams.EventTypeToolUpdate).NormalizedPayload.SubagentTask()
	require.Equal(t, "One problem found", idle.ResultText)
	require.Equal(t, "Read the files", idle.Prompt)
}
