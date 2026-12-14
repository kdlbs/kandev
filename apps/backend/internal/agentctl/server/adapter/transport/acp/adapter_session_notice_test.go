package acp

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/adapter/transport/shared"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/stretchr/testify/require"
)

func TestSessionNoticeAfterResumeOfDifferentSession(t *testing.T) {
	a, _ := newCopilotRestoreTestAdapter(t)
	a.capabilities.SessionCapabilities.Resume = &acp.SessionResumeCapabilities{}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	require.ErrorContains(t, a.ResumeSession(ctx, "obsolete-session", nil), "session was replaced")
	a.handleACPUpdate(acp.SessionNotification{
		SessionId: "session-1",
		Update:    acp.UpdateNotice(acp.NoticeSeverityInfo, "Current session advisory"),
	}, 0)

	var notices []string
	for _, event := range drainEvents(a) {
		if event.Type == streams.EventTypeSessionNotice {
			notices = append(notices, event.SessionNotice.Title)
		}
	}
	require.Equal(t, []string{"Current session advisory"}, notices)
}

func TestSessionNoticeACPWireOwnership(t *testing.T) {
	a := NewAdapter(&shared.Config{AgentID: "claude-acp", WorkDir: t.TempDir(), SessionNotices: true}, logger.Default())
	t.Cleanup(func() { _ = a.Close() })
	require.NotNil(t, a.sessionClientCapabilities().Session.Notices)
	dispatch := func(sessionID string, wire string) {
		t.Helper()
		var update acp.SessionUpdate
		require.NoError(t, json.Unmarshal([]byte(wire), &update))
		a.handleACPUpdate(acp.SessionNotification{SessionId: acp.SessionId(sessionID), Update: update}, 7)
	}
	const wire = `{"sessionUpdate":"notice","severity":"warning","title":"Model fallback","description":"<code>plain text</code>"}`
	a.sessionCreationPending = true
	dispatch("foreign-thread", wire)
	dispatch("claude-thread", wire)
	require.Empty(t, a.Updates())
	a.mu.Lock()
	a.sessionID = "claude-thread"
	a.sessionCreationPending = false
	a.mu.Unlock()
	a.flushPendingCopilotNative()
	select {
	case event := <-a.Updates():
		require.Equal(t, streams.EventTypeSessionNotice, event.Type)
		require.Zero(t, event.PromptGeneration)
		require.Equal(t, &streams.SessionNotice{
			AgentType: "claude-acp", Severity: "warning", Title: "Model fallback",
			Description: "<code>plain text</code>",
		}, event.SessionNotice)
	default:
		t.Fatal("bound Claude notice was lost during startup")
	}
	require.Empty(t, a.Updates(), "foreign startup notice must not be delivered")

	a.isLoadingSession = true
	dispatch("claude-thread", wire)
	require.Empty(t, a.Updates(), "load replay must not emit a second notice")
	a.isLoadingSession = false
	dispatch("claude-thread", `{"sessionUpdate":"notice","severity":"future","title":"Future advisory"}`)
	select {
	case event := <-a.Updates():
		require.Equal(t, streams.SessionNoticeInfo, event.SessionNotice.Severity)
	default:
		t.Fatal("unknown notice severity did not retain advisory text")
	}
	a.cfg.SessionNotices = false
	require.Nil(t, a.sessionClientCapabilities().Session.Notices)
	dispatch("claude-thread", wire)
	require.Empty(t, a.Updates(), "unnegotiated notices must not be delivered")
}

func TestSessionNoticeCopilotStructuredAdvisories(t *testing.T) {
	a := newCopilotSkillBudgetTestAdapter(t, true)
	a.mu.Lock()
	a.sessionID = testNativeWarningID
	a.mu.Unlock()

	const nativeWarning = `{"sessionId":"native-skill-budget-1","type":"session.warning",
		"data":{"warningType":"mcp","message":"MCP server unavailable"}}`
	a.handleCopilotNativeWork(decodeTestSkillBudgetWarning(t, json.RawMessage(nativeWarning)))
	select {
	case event := <-a.Updates():
		require.Equal(t, streams.EventTypeSessionNotice, event.Type)
		require.Equal(t, &streams.SessionNotice{
			AgentType: streams.SessionNoticeCopilotAgent,
			Severity:  streams.SessionNoticeWarning,
			Title:     "MCP server unavailable",
		}, event.SessionNotice)
		require.Empty(t, event.Text)
	default:
		t.Fatal("structured Copilot warning did not produce a session notice")
	}

	for _, data := range []string{
		`{"warningType":"policy_blocked","message":"Blocked"}`,
		`{"warningType":"mcp","message":"Request linked","originatingMessageId":"prompt-1"}`,
		`{"warningType":"mcp","message":"Action required","remediation":{"type":"sign_in"}}`,
	} {
		params := json.RawMessage(`{"sessionId":"native-skill-budget-1","type":"session.warning","data":` + data + `}`)
		a.handleCopilotNativeWork(decodeTestSkillBudgetWarning(t, params))
		select {
		case event := <-a.Updates():
			t.Fatalf("request or action-bearing warning became an advisory: %+v", event)
		default:
		}
	}

	a.handleCopilotNativeWork(decodeTestSkillBudgetWarning(t, copilotSkillBudgetWarningParams(
		t, testNativeWarningID, streams.SessionNoticeManagedPlugins, "Provider-specific plugin details", nil,
	)))
	select {
	case event := <-a.Updates():
		require.Equal(t, streams.EventTypeSessionNotice, event.Type)
		require.Equal(t, streams.SessionNoticeManagedPlugins, event.SessionNotice.Condition)
		require.Empty(t, event.SessionNotice.Description)
	default:
		t.Fatal("structured managed-plugin warning did not produce a session notice")
	}
}
