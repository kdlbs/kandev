package main

import (
	"context"
	"os"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

const (
	copilotSkillBudgetFixtureEnv     = "E2E_MOCK_COPILOT_SKILL_BUDGET"
	copilotSkillBudgetSignalEnv      = "E2E_MOCK_COPILOT_SKILL_BUDGET_SIGNAL"
	copilotSkillBudgetSetupSignalEnv = "E2E_MOCK_COPILOT_SKILL_BUDGET_SETUP_SIGNAL"
	copilotNativeTypeWarning         = "session.warning"
	copilotSkillBudgetSetupPrompt    = "/e2e:copilot-skill-budget-setup"
	copilotSkillBudgetFirstMessage   = "4 of 4 skills exceeded the 100-character skill prompt budget and were partially or completely redacted. Set SKILL_CHAR_BUDGET to adjust (too many skills can degrade model performance)."
	copilotSkillBudgetLaterMessage   = "3 of 4 skills exceeded the 450-character skill prompt budget and were partially or completely redacted. Set SKILL_CHAR_BUDGET to adjust (too many skills can degrade model performance)."
	copilotSkillBudgetWarningType    = "skill_budget"
	copilotConnectorWarningType      = "managed_connectors_unavailable"
	copilotConnectorMessage          = "Connected Connectors could not be loaded; existing local and self-hosted MCP servers remain available."
)

func copilotSkillBudgetFixtureEnabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv(copilotSkillBudgetFixtureEnv)), "true")
}

// copilotSkillBudgetSubscriptionRequested verifies the exact warning event this
// fixture depends on. The fixture must not emit frames a real client did not
// subscribe to, or the E2E would not prove negotiation.
func copilotSkillBudgetSubscriptionRequested(caps acp.ClientCapabilities) bool {
	meta, ok := caps.Meta[copilotCapabilityMetaKey].(map[string]any)
	if !ok {
		return false
	}
	switch events := meta["events"].(type) {
	case []string:
		for _, event := range events {
			if event == copilotNativeTypeWarning {
				return true
			}
		}
	case []any:
		for _, raw := range events {
			if event, ok := raw.(string); ok && event == copilotNativeTypeWarning {
				return true
			}
		}
	}
	return false
}

// handleCopilotSkillBudgetFixture emits a setup reply to anchor the warning's
// transcript position, then waits for the test to release the idle reports.
func (a *mockAgent) handleCopilotSkillBudgetFixture(
	ctx context.Context,
	sessionID acp.SessionId,
	prompt string,
) (acp.PromptResponse, error, bool) {
	if !copilotSkillBudgetFixtureEnabled() {
		return acp.PromptResponse{}, nil, false
	}
	if strings.TrimSpace(stripKandevSystem(prompt)) != copilotSkillBudgetSetupPrompt {
		return acp.PromptResponse{}, nil, false
	}
	if !a.waitForCopilotSkillBudgetSetupSignal(ctx) {
		return acp.PromptResponse{}, ctx.Err(), true
	}
	traceACP("copilot_skill_budget_setup", string(sessionID), nil)
	if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: sessionID,
		Update:    acp.UpdateAgentMessageText("Copilot skill budget fixture ready."),
	}); err != nil {
		return acp.PromptResponse{}, err, true
	}
	// The prompt context is canceled when this handler returns; the idle pairs
	// intentionally arrive after the setup turn closes.
	go a.emitCopilotSkillBudgetIdlePairs(context.Background(), sessionID)
	return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil, true
}

// emitCopilotSkillBudgetStartupPair writes the native warnings and their paired
// assistant text before the session/new response. The real provider emits both
// frames ahead of the response, so the adapter must bind them afterwards. The
// connector pair matches the capture in issue #5878 and precedes the existing
// skill budget pair.
func (a *mockAgent) emitCopilotSkillBudgetStartupPair(sessionID acp.SessionId) error {
	if !copilotSkillBudgetFixtureEnabled() || !a.copilotSkillBudgetFixtureSubscribed() || a.conn == nil {
		return nil
	}
	traceACP("copilot_skill_budget_startup", string(sessionID), nil)
	if err := a.emitCopilotNativeWarningPair(sessionID, copilotConnectorWarningType,
		copilotConnectorMessage); err != nil {
		return err
	}
	return a.emitCopilotNativeWarningPair(sessionID, copilotSkillBudgetWarningType,
		copilotSkillBudgetFirstMessage)
}

func (a *mockAgent) emitCopilotSkillBudgetIdlePairs(ctx context.Context, sessionID acp.SessionId) {
	if !copilotSkillBudgetFixtureEnabled() || !a.copilotSkillBudgetFixtureSubscribed() {
		return
	}
	if !a.waitForCopilotSkillBudgetSignal(ctx) {
		return
	}
	traceACP("copilot_skill_budget_idle", string(sessionID), map[string]string{"attempt": "1"})
	if err := a.emitCopilotNativeWarningPair(sessionID, copilotSkillBudgetWarningType,
		copilotSkillBudgetFirstMessage); err != nil {
		return
	}
	select {
	case <-ctx.Done():
		return
	case <-time.After(500 * time.Millisecond):
	}
	traceACP("copilot_skill_budget_idle", string(sessionID), map[string]string{"attempt": "2"})
	_ = a.emitCopilotNativeWarningPair(sessionID, copilotSkillBudgetWarningType,
		copilotSkillBudgetLaterMessage)
}

// waitForCopilotSkillBudgetSignal gates idle reports on the E2E signal file so
// the test proves the startup pair committed before the first idle repeat.
func (a *mockAgent) waitForCopilotSkillBudgetSignal(ctx context.Context) bool {
	path := strings.TrimSpace(os.Getenv(copilotSkillBudgetSignalEnv))
	if path == "" {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(2 * time.Second):
			return true
		}
	}
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.NewTimer(60 * time.Second)
	defer timeout.Stop()
	for {
		if _, err := os.Stat(path); err == nil {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-timeout.C:
			return false
		case <-ticker.C:
		}
	}
}

func (a *mockAgent) waitForCopilotSkillBudgetSetupSignal(ctx context.Context) bool {
	path := strings.TrimSpace(os.Getenv(copilotSkillBudgetSetupSignalEnv))
	if path == "" {
		return true
	}
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := os.Stat(path); err == nil {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
}

func (a *mockAgent) copilotSkillBudgetFixtureSubscribed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.copilotSkillBudgetSubscribed
}

func (a *mockAgent) emitCopilotNativeWarningPair(
	sessionID acp.SessionId,
	warningType, message string,
) error {
	if err := a.rawOut.writeJSONRPC(map[string]any{
		"jsonrpc": "2.0",
		"method":  copilotNativeFixtureMethod,
		"params": map[string]any{
			"sessionId": string(sessionID),
			"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
			"type":      copilotNativeTypeWarning,
			"data": map[string]any{
				"warningType": warningType,
				"message":     message,
			},
		},
	}); err != nil {
		return err
	}
	return a.conn.SessionUpdate(context.Background(), acp.SessionNotification{
		SessionId: sessionID,
		Update:    acp.UpdateAgentMessageText("Warning: " + message),
	})
}
