package acp

import (
	"encoding/json"
	"strings"
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/adapter/transport/shared"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
)

const (
	testSkillBudgetMessage = "4 of 4 skills exceeded the 100-character skill prompt budget and were partially or completely redacted. Set SKILL_CHAR_BUDGET to adjust (too many skills can degrade model performance)."
	testNativeWarningID    = "native-skill-budget-1"
)

func newCopilotSkillBudgetTestAdapter(t *testing.T, enabled bool) *Adapter {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console"})
	if err != nil {
		t.Fatalf("new logger: %v", err)
	}
	a := NewAdapter(&shared.Config{
		AgentID:                    copilotAgentID,
		WorkDir:                    t.TempDir(),
		CopilotNativeSessionEvents: true,
		SessionNotices:             enabled,
	}, log)
	t.Cleanup(func() { _ = a.Close() })
	a.mu.Lock()
	a.copilotNativeActive.Store(true)
	a.mu.Unlock()
	return a
}

func copilotSkillBudgetWarningParams(
	t *testing.T,
	sessionID, warningType, message string,
	agentID *string,
) json.RawMessage {
	t.Helper()
	params := map[string]any{
		"sessionId": sessionID,
		"type":      copilotNativeTypeWarning,
		"data": map[string]any{
			"warningType": warningType,
			"message":     message,
		},
	}
	if agentID != nil {
		params["agentId"] = *agentID
	}
	encoded, err := json.Marshal(params)
	if err != nil {
		t.Fatalf("marshal warning params: %v", err)
	}
	return encoded
}

func decodeTestSkillBudgetWarning(t *testing.T, params json.RawMessage) decodedCopilotNativeEvent {
	t.Helper()
	event, ok := decodeCopilotNativeEvent(copilotSessionEventMethod, params)
	if !ok {
		t.Fatalf("decodeCopilotNativeEvent rejected %s", params)
	}
	return event
}

func skillBudgetEcho(message string) acpsdk.SessionUpdate {
	return warningChunkText("Warning: " + message)
}

func warningEvents(events []AgentEvent) []AgentEvent {
	var warnings []AgentEvent
	for _, event := range events {
		if event.Type == streams.EventTypeSessionNotice && event.SessionNotice != nil && event.SessionNotice.Condition == streams.SessionNoticeSkillBudget {
			warnings = append(warnings, event)
		}
	}
	return warnings
}

func messageChunkEvents(events []AgentEvent) []AgentEvent {
	var chunks []AgentEvent
	for _, event := range events {
		if event.Type == streams.EventTypeMessageChunk {
			chunks = append(chunks, event)
		}
	}
	return chunks
}

func TestCopilotSkillBudgetWarningBypassesAssistantOutput(t *testing.T) {
	a := newCopilotSkillBudgetTestAdapter(t, true)
	a.mu.Lock()
	a.bindingCopilotNative = true
	a.sessionCreationPending = true
	a.mu.Unlock()

	// The startup pair arrives before the session/new response.
	warning := decodeTestSkillBudgetWarning(t,
		copilotSkillBudgetWarningParams(t, testNativeWarningID, copilotWarningTypeSkillBudget,
			testSkillBudgetMessage, nil))
	a.handleCopilotNativeWork(warning)
	a.handleACPUpdate(makeNotification(testNativeWarningID, skillBudgetEcho(testSkillBudgetMessage)), 0)
	if got := drainEvents(a); len(got) != 0 {
		t.Fatalf("startup pair emitted before binding = %+v, want none", got)
	}
	if !a.installNativeBindingBarrier(testNativeWarningID, false, false) {
		t.Fatal("binding barrier failed")
	}
	startup := drainEvents(a)
	if len(startup) != 1 || startup[0].Type != streams.EventTypeSessionNotice {
		t.Fatalf("startup events = %+v, want one typed warning", startup)
	}
	if got := warningEvents(startup)[0].SessionNotice.Description; got != testSkillBudgetMessage {
		t.Fatalf("startup warning text = %#v", got)
	}

	// Four idle repeats follow command updates and must stay zero-echo.
	for attempt := 1; attempt <= 4; attempt++ {
		a.handleCopilotNativeWork(warning)
		a.handleACPUpdate(makeNotification(testNativeWarningID, skillBudgetEcho(testSkillBudgetMessage)), 0)
		events := drainEvents(a)
		if len(messageChunkEvents(events)) != 0 {
			t.Fatalf("idle pair %d emitted assistant chunks: %+v", attempt, events)
		}
		if len(warningEvents(events)) != 1 {
			t.Fatalf("idle pair %d events = %+v, want one warning", attempt, events)
		}
	}
}

func TestCopilotSkillBudgetWarningPairBoundaries(t *testing.T) {
	t.Run("native warning without echo still publishes", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.sessionID = testNativeWarningID
		a.mu.Unlock()
		warning := decodeTestSkillBudgetWarning(t,
			copilotSkillBudgetWarningParams(t, testNativeWarningID, copilotWarningTypeSkillBudget,
				testSkillBudgetMessage, nil))
		a.handleCopilotNativeWork(warning)
		events := drainEvents(a)
		if len(warningEvents(events)) != 1 || len(messageChunkEvents(events)) != 0 {
			t.Fatalf("native-only warning events = %+v", events)
		}
		a.handleACPUpdate(makeNotification(testNativeWarningID, acpsdk.UpdateAgentMessageText("ordinary reply")), 0)
		events = drainEvents(a)
		if len(messageChunkEvents(events)) != 1 {
			t.Fatalf("later ordinary chunk events = %+v", events)
		}
	})

	t.Run("intervening native notification clears the candidate", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.sessionID = testNativeWarningID
		a.mu.Unlock()
		warning := decodeTestSkillBudgetWarning(t,
			copilotSkillBudgetWarningParams(t, testNativeWarningID, copilotWarningTypeSkillBudget,
				testSkillBudgetMessage, nil))
		a.handleCopilotNativeWork(warning)
		a.handleCopilotNativeWork(decodeTestCopilotEvent(t, copilotUsageParams(t, nil, 10, 100)))
		drainEvents(a)
		a.handleACPUpdate(makeNotification(testNativeWarningID, skillBudgetEcho(testSkillBudgetMessage)), 0)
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
		warning := decodeTestSkillBudgetWarning(t,
			copilotSkillBudgetWarningParams(t, testNativeWarningID, copilotWarningTypeSkillBudget,
				testSkillBudgetMessage, nil))
		a.handleCopilotNativeWork(warning)
		a.handleACPUpdate(makeNotification(testNativeWarningID, skillBudgetEcho(testSkillBudgetMessage)), 0)
		drainEvents(a)
		a.handleACPUpdate(makeNotification(testNativeWarningID, skillBudgetEcho(testSkillBudgetMessage)), 0)
		events := drainEvents(a)
		if len(messageChunkEvents(events)) != 1 {
			t.Fatalf("second echo events = %+v, want one ordinary chunk", events)
		}
	})

	t.Run("different text is not the pair", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.sessionID = testNativeWarningID
		a.mu.Unlock()
		warning := decodeTestSkillBudgetWarning(t,
			copilotSkillBudgetWarningParams(t, testNativeWarningID, copilotWarningTypeSkillBudget,
				testSkillBudgetMessage, nil))
		a.handleCopilotNativeWork(warning)
		a.handleACPUpdate(makeNotification(testNativeWarningID,
			warningChunkText("Warning: a different budget message")), 0)
		events := drainEvents(a)
		if len(messageChunkEvents(events)) != 1 {
			t.Fatalf("different text events = %+v, want one ordinary chunk", events)
		}
	})

	for _, tc := range []struct {
		name        string
		agentID     *string
		sessionID   string
		warningType string
		message     string
	}{
		{name: "child warning", agentID: acpsdk.Ptr("child-1"), sessionID: testNativeWarningID, warningType: copilotWarningTypeSkillBudget, message: testSkillBudgetMessage},
		{name: "stale session", sessionID: "stale-session", warningType: copilotWarningTypeSkillBudget, message: testSkillBudgetMessage},
		{name: "other warning condition", sessionID: testNativeWarningID, warningType: "other_warning", message: testSkillBudgetMessage},
		{name: "blank message", sessionID: testNativeWarningID, warningType: copilotWarningTypeSkillBudget, message: "   "},
		{name: "oversized message", sessionID: testNativeWarningID, warningType: copilotWarningTypeSkillBudget, message: strings.Repeat("x", copilotSkillBudgetWarningMaxMessageBytes+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newCopilotSkillBudgetTestAdapter(t, true)
			a.mu.Lock()
			a.sessionID = testNativeWarningID
			a.mu.Unlock()
			warning := decodeTestSkillBudgetWarning(t,
				copilotSkillBudgetWarningParams(t, tc.sessionID, tc.warningType, tc.message, tc.agentID))
			a.handleCopilotNativeWork(warning)
			events := drainEvents(a)
			if len(warningEvents(events)) != 0 || len(messageChunkEvents(events)) != 0 {
				t.Fatalf("unqualified warning events = %+v", events)
			}
		})
	}

	t.Run("full startup buffer does not arm the echo", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.bindingCopilotNative = true
		a.sessionCreationPending = true
		for index := 0; index < copilotPendingNativeLimit; index++ {
			a.pendingCopilotNative = append(a.pendingCopilotNative,
				decodeTestCopilotEvent(t, copilotUsageParams(t, nil, 1, 100)))
		}
		a.mu.Unlock()
		warning := decodeTestSkillBudgetWarning(t,
			copilotSkillBudgetWarningParams(t, testNativeWarningID, copilotWarningTypeSkillBudget,
				testSkillBudgetMessage, nil))
		a.handleCopilotNativeWork(warning)
		a.handleACPUpdate(makeNotification(testNativeWarningID, skillBudgetEcho(testSkillBudgetMessage)), 0)
		events := drainEvents(a)
		if len(messageChunkEvents(events)) != 1 {
			t.Fatalf("overflow echo events = %+v, want ordinary chunk", events)
		}
		a.mu.Lock()
		droppedCoverage := a.pendingCopilotNativeDropped
		pending := len(a.pendingCopilotNative)
		a.mu.Unlock()
		if droppedCoverage {
			t.Fatal("warning-only overflow marked compaction coverage as partial")
		}
		if pending != copilotPendingNativeLimit {
			t.Fatalf("pending buffer = %d, want %d usage events without the warning",
				pending, copilotPendingNativeLimit)
		}
		a.discardPendingSessionStartupWarnings()
	})

	t.Run("failed binding clears the candidate", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.bindingCopilotNative = true
		a.sessionCreationPending = true
		a.mu.Unlock()
		warning := decodeTestSkillBudgetWarning(t,
			copilotSkillBudgetWarningParams(t, testNativeWarningID, copilotWarningTypeSkillBudget,
				testSkillBudgetMessage, nil))
		a.handleCopilotNativeWork(warning)
		a.lifetimeCancel()
		if a.installNativeBindingBarrier(testNativeWarningID, false, false) {
			t.Fatal("binding barrier unexpectedly succeeded after shutdown")
		}
		a.mu.Lock()
		if a.pendingCopilotWarningEcho != nil || len(a.pendingCopilotNative) != 0 {
			a.mu.Unlock()
			t.Fatalf("failed binding retained warning state")
		}
		a.mu.Unlock()
	})

	t.Run("load replay drops warnings and echoes", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.sessionID = testNativeWarningID
		a.loadingSessionID = testNativeWarningID
		a.isLoadingSession = true
		a.mu.Unlock()
		warning := decodeTestSkillBudgetWarning(t,
			copilotSkillBudgetWarningParams(t, testNativeWarningID, copilotWarningTypeSkillBudget,
				testSkillBudgetMessage, nil))
		a.handleCopilotNativeWork(warning)
		a.handleACPUpdate(makeNotification(testNativeWarningID, skillBudgetEcho(testSkillBudgetMessage)), 0)
		if events := drainEvents(a); len(events) != 0 {
			t.Fatalf("load replay events = %+v, want none", events)
		}
	})

	t.Run("warning opt-in absent keeps ordinary handling", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, false)
		a.mu.Lock()
		a.sessionID = testNativeWarningID
		a.mu.Unlock()
		warning := decodeTestSkillBudgetWarning(t,
			copilotSkillBudgetWarningParams(t, testNativeWarningID, copilotWarningTypeSkillBudget,
				testSkillBudgetMessage, nil))
		a.handleCopilotNativeWork(warning)
		a.handleACPUpdate(makeNotification(testNativeWarningID, skillBudgetEcho(testSkillBudgetMessage)), 0)
		events := drainEvents(a)
		if len(warningEvents(events)) != 0 || len(messageChunkEvents(events)) != 1 {
			t.Fatalf("disabled opt-in events = %+v, want one ordinary chunk", events)
		}
	})
}

func TestCopilotSkillBudgetWarningMatchesEchoWithProviderWhitespace(t *testing.T) {
	const spacedMessage = "  4 of 4 skills exceeded the 100-character budget.  "
	t.Run("exact echo matches the original text", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.sessionID = testNativeWarningID
		a.mu.Unlock()
		warning := decodeTestSkillBudgetWarning(t,
			copilotSkillBudgetWarningParams(t, testNativeWarningID, copilotWarningTypeSkillBudget,
				spacedMessage, nil))
		a.handleCopilotNativeWork(warning)
		a.handleACPUpdate(makeNotification(testNativeWarningID,
			warningChunkText("Warning: "+spacedMessage)), 0)
		events := drainEvents(a)
		if len(warningEvents(events)) != 1 || len(messageChunkEvents(events)) != 0 {
			t.Fatalf("exact echo events = %+v, want one warning and no chunk", events)
		}
		if got := warningEvents(events)[0].SessionNotice.Description; got != strings.TrimSpace(spacedMessage) {
			t.Fatalf("warning text = %#v, want the original provider text", got)
		}
	})

	t.Run("trimmed echo remains ordinary", func(t *testing.T) {
		a := newCopilotSkillBudgetTestAdapter(t, true)
		a.mu.Lock()
		a.sessionID = testNativeWarningID
		a.mu.Unlock()
		warning := decodeTestSkillBudgetWarning(t,
			copilotSkillBudgetWarningParams(t, testNativeWarningID, copilotWarningTypeSkillBudget,
				spacedMessage, nil))
		a.handleCopilotNativeWork(warning)
		a.handleACPUpdate(makeNotification(testNativeWarningID,
			warningChunkText("Warning: "+strings.TrimSpace(spacedMessage))), 0)
		events := drainEvents(a)
		if len(messageChunkEvents(events)) != 1 {
			t.Fatalf("trimmed echo events = %+v, want one ordinary chunk", events)
		}
	})
}
