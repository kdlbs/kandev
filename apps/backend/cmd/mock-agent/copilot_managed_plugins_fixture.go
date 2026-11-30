package main

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

const (
	copilotManagedPluginsFixtureEnv  = "E2E_MOCK_COPILOT_MANAGED_PLUGINS"
	copilotManagedPluginsSetupPrompt = "/e2e:copilot-managed-plugins-setup"

	copilotManagedPluginsWarning = "Some plugins required by your organization admin could not be prepared. Continuing with the current setup.\n\nCould not reach the marketplace remote https://plugins.example.invalid/catalog.json: connection refused"
)

func copilotManagedPluginsFixtureEnabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv(copilotManagedPluginsFixtureEnv)), "true")
}

// handleCopilotManagedPluginsFixture completes the setup prompt without
// assistant text so the transcript exposes the promptless idle warnings.
func (a *mockAgent) handleCopilotManagedPluginsFixture(
	ctx context.Context,
	sessionID acp.SessionId,
	prompt string,
) (acp.PromptResponse, error, bool) {
	if !copilotManagedPluginsFixtureEnabled() {
		return acp.PromptResponse{}, nil, false
	}
	if strings.TrimSpace(stripKandevSystem(prompt)) != copilotManagedPluginsSetupPrompt {
		return acp.PromptResponse{}, nil, false
	}
	traceACP("copilot_managed_plugins_setup", string(sessionID), nil)
	return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil, true
}

// emitCopilotManagedPluginsWarningsAfterDelay reproduces two idle background
// refresh failures after the session/new response has flushed. The warnings
// arrive outside a prompt, matching the reported retry behavior.
func (a *mockAgent) emitCopilotManagedPluginsWarningsAfterDelay(sessionID acp.SessionId) {
	if !copilotManagedPluginsFixtureEnabled() {
		return
	}
	time.Sleep(8 * time.Second)
	a.emitCopilotManagedPluginsWarnings(sessionID)
}

func (a *mockAgent) emitCopilotManagedPluginsWarnings(sessionID acp.SessionId) {
	for attempt := 1; attempt <= 2; attempt++ {
		traceACP("copilot_managed_plugins_warning", string(sessionID), map[string]string{
			"attempt": strconv.Itoa(attempt),
		})
		err := a.conn.SessionUpdate(context.Background(), acp.SessionNotification{
			SessionId: sessionID,
			Update:    acp.UpdateAgentMessageText(copilotManagedPluginsWarning),
		})
		if err != nil {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
}
