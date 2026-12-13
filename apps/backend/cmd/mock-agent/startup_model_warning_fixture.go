package main

import (
	"context"
	"os"
	"strings"

	acp "github.com/coder/acp-go-sdk"
)

const (
	startupModelWarningFixtureEnv = "E2E_MOCK_STARTUP_MODEL_WARNING"
	startupModelWarningRecorded   = "mock-smart"
	startupModelWarningStarting   = "mock-fast"
)

// maybeEmitStartupModelWarning emits the resume warning only while the host
// applies the model option.
func (a *mockAgent) maybeEmitStartupModelWarning(
	ctx context.Context,
	value *acp.SetSessionConfigOptionValueId,
) error {
	if value == nil || value.ConfigId != modelConfigID {
		return nil
	}
	return a.emitStartupModelWarningFixture(ctx, value.SessionId)
}

// emitStartupModelWarningFixture reproduces the Codex resume warning while the
// host applies the saved model. The mode only chooses which profile model the
// E2E uses; evidence is always explicit so the lifecycle decision can be
// verified without depending on the provider text parser.
func (a *mockAgent) emitStartupModelWarningFixture(ctx context.Context, sessionID acp.SessionId) error {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv(startupModelWarningFixtureEnv)))
	if mode != "hidden" && mode != "visible" {
		return nil
	}
	a.mu.Lock()
	if a.startupModelWarningEmitted == nil {
		a.startupModelWarningEmitted = make(map[acp.SessionId]bool)
	}
	if !a.startupModelWarningResumed[sessionID] || a.startupModelWarningEmitted[sessionID] {
		a.mu.Unlock()
		return nil
	}
	a.startupModelWarningEmitted[sessionID] = true
	connection := a.conn
	a.mu.Unlock()
	if connection == nil {
		return nil
	}
	traceACP("startup_model_warning", string(sessionID), map[string]string{"mode": mode})
	update := acp.UpdateNotice(acp.NoticeSeverityWarning,
		"This session was recorded with model `"+startupModelWarningRecorded+"` but is resuming with `"+
			startupModelWarningStarting+"`. Consider switching back to `"+startupModelWarningRecorded+
			"` as it may affect Codex performance.")
	update.Notice.Meta = map[string]any{"startup_model": map[string]any{
		"recorded_model": startupModelWarningRecorded,
		"starting_model": startupModelWarningStarting,
	}}
	if err := connection.SessionUpdate(ctx, acp.SessionNotification{SessionId: sessionID, Update: update}); err != nil {
		return err
	}
	// The host must persist the pending notice before the config response closes the startup window.
	if release := os.Getenv("E2E_MOCK_STARTUP_MODEL_WARNING_RELEASE"); release != "" {
		return waitForScriptFile(ctx, release)
	}
	return nil
}
