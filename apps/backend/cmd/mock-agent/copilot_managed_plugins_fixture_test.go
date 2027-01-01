package main

import (
	"testing"

	acp "github.com/coder/acp-go-sdk"
)

func TestCopilotManagedPluginsFixtureEmitsTwoIdleWarnings(t *testing.T) {
	t.Setenv(copilotManagedPluginsFixtureEnv, "true")
	const sessionID = acp.SessionId("copilot-managed-plugins-session")
	updater := &recordingSessionUpdater{}
	agent := &mockAgent{conn: updater}

	agent.emitCopilotManagedPluginsWarnings(sessionID)

	if len(updater.updates) != 2 {
		t.Fatalf("warning updates = %d, want two idle retries", len(updater.updates))
	}
	for _, update := range updater.updates {
		chunk := update.Update.AgentMessageChunk
		if chunk == nil || chunk.MessageId != nil || chunk.Content.Text == nil ||
			chunk.Content.Text.Text != copilotManagedPluginsWarning {
			t.Fatalf("warning frame = %+v, want the sanitized uncorrelated warning", chunk)
		}
	}
}
