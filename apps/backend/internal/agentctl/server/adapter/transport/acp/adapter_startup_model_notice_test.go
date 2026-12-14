package acp

import (
	"encoding/json"
	"strings"
	"testing"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/adapter/transport/shared"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/stretchr/testify/require"
)

const codexStartupWarning = "This session was recorded with model `gpt-6.2-sol` but is resuming with `gpt-6.1-sol`. Consider switching back to `gpt-6.2-sol` as it may affect Codex performance."

func TestStartupModelWarningDialect(t *testing.T) {
	codex := newACPDialect(codexAgentID)
	evidence, ok := codex.noticeStartupModelEvidence(acp.SessionUpdateNotice{
		Severity: acp.NoticeSeverityWarning, Title: codexStartupWarning,
	})
	require.True(t, ok)
	require.Equal(t, streams.SessionNoticeStartupModel{
		RecordedModel: "gpt-6.2-sol", StartingModel: "gpt-6.1-sol",
	}, evidence)

	varied := strings.ReplaceAll(codexStartupWarning, "gpt-6.2-sol", "gpt-7.0-max")
	varied = strings.ReplaceAll(varied, "gpt-6.1-sol", "gpt-7.0-mini")
	evidence, ok = codex.noticeStartupModelEvidence(acp.SessionUpdateNotice{
		Severity: acp.NoticeSeverityWarning, Title: varied,
	})
	require.True(t, ok)
	require.Equal(t, streams.SessionNoticeStartupModel{
		RecordedModel: "gpt-7.0-max", StartingModel: "gpt-7.0-mini",
	}, evidence)

	description := "Extra guidance"
	for name, tc := range map[string]acp.SessionUpdateNotice{
		"fallback text": {
			Severity: acp.NoticeSeverityWarning,
			Title:    "Model fallback",
		},
		"claude fallback advisory": {
			Severity: acp.NoticeSeverityWarning,
			Title:    "Claude continued with another model",
		},
		"other severity": {
			Severity: acp.NoticeSeverityError, Title: codexStartupWarning,
		},
		"description present": {
			Severity: acp.NoticeSeverityWarning, Title: codexStartupWarning,
			Description: &description,
		},
		"missing final period": {
			Severity: acp.NoticeSeverityWarning,
			Title:    strings.TrimSuffix(codexStartupWarning, "."),
		},
		"extra advice": {
			Severity: acp.NoticeSeverityWarning,
			Title:    codexStartupWarning + " Try /model.",
		},
		"same ids": {
			Severity: acp.NoticeSeverityWarning,
			Title: strings.ReplaceAll(codexStartupWarning,
				"`gpt-6.1-sol`", "`gpt-6.2-sol`"),
		},
		"empty id": {
			Severity: acp.NoticeSeverityWarning,
			Title: strings.ReplaceAll(codexStartupWarning,
				"`gpt-6.1-sol`", "``"),
		},
		"whitespace id": {
			Severity: acp.NoticeSeverityWarning,
			Title: strings.ReplaceAll(codexStartupWarning,
				"`gpt-6.1-sol`", "`gpt 6.1`"),
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, matched := codex.noticeStartupModelEvidence(tc)
			require.False(t, matched)
		})
	}

	for _, agent := range []string{"claude-acp", "opencode", "mock-agent"} {
		dialect := newACPDialect(agent)
		if agent == "mock-agent" {
			_, matched := dialect.noticeStartupModelEvidence(acp.SessionUpdateNotice{
				Severity: acp.NoticeSeverityWarning, Title: codexStartupWarning,
			})
			require.False(t, matched, "mock evidence requires explicit structured input")
			continue
		}
		_, matched := dialect.noticeStartupModelEvidence(acp.SessionUpdateNotice{
			Severity: acp.NoticeSeverityWarning, Title: codexStartupWarning,
		})
		require.False(t, matched, "%s must not inherit the Codex text rule", agent)
	}
}

func TestStartupModelWarningBindsEvidenceAfterResume(t *testing.T) {
	a := NewAdapter(&shared.Config{
		AgentID: codexAgentID, WorkDir: t.TempDir(), SessionNotices: true,
	}, logger.Default())
	t.Cleanup(func() { _ = a.Close() })
	a.mu.Lock()
	a.sessionID = "codex-thread"
	a.mu.Unlock()

	wire, err := json.Marshal(acp.UpdateNotice(acp.NoticeSeverityWarning, codexStartupWarning))
	require.NoError(t, err)
	var update acp.SessionUpdate
	require.NoError(t, json.Unmarshal(wire, &update))
	a.handleACPUpdate(acp.SessionNotification{SessionId: "codex-thread", Update: update}, 3)

	select {
	case event := <-a.Updates():
		require.Equal(t, streams.EventTypeSessionNotice, event.Type)
		require.NotNil(t, event.SessionNotice.StartupModel)
		require.Equal(t, streams.SessionNoticeStartupModel{
			RecordedModel: "gpt-6.2-sol", StartingModel: "gpt-6.1-sol",
		}, *event.SessionNotice.StartupModel)
		require.Equal(t, codexStartupWarning, event.SessionNotice.Title)
	default:
		t.Fatal("startup model warning did not produce a session notice")
	}

	// Provider history replay stays suppressed even when the recognized
	// warning shape appears again.
	a.isLoadingSession = true
	a.handleACPUpdate(acp.SessionNotification{SessionId: "codex-thread", Update: update}, 4)
	a.isLoadingSession = false
	require.Empty(t, a.Updates())
}

func TestStartupModelWarningRequiresNoticeCapability(t *testing.T) {
	a := NewAdapter(&shared.Config{
		AgentID: codexAgentID, WorkDir: t.TempDir(), SessionNotices: false,
	}, logger.Default())
	t.Cleanup(func() { _ = a.Close() })
	a.mu.Lock()
	a.sessionID = "codex-thread"
	a.mu.Unlock()
	a.handleACPUpdate(acp.SessionNotification{
		SessionId: "codex-thread",
		Update:    acp.UpdateNotice(acp.NoticeSeverityWarning, codexStartupWarning),
	}, 1)
	require.Empty(t, a.Updates())
}

func TestMockStartupModelWarningUsesExplicitEvidence(t *testing.T) {
	a := NewAdapter(&shared.Config{
		AgentID: "mock-agent", WorkDir: t.TempDir(), SessionNotices: true,
	}, logger.Default())
	t.Cleanup(func() { _ = a.Close() })
	a.mu.Lock()
	a.sessionID = "mock-thread"
	a.mu.Unlock()
	notice := acp.UpdateNotice(acp.NoticeSeverityWarning, "Recorded model differs")
	notice.Notice.Meta = map[string]any{"startup_model": map[string]any{
		"recorded_model": "mock-smart", "starting_model": "mock-fast",
	}}
	a.handleACPUpdate(acp.SessionNotification{SessionId: "mock-thread", Update: notice}, 1)
	select {
	case event := <-a.Updates():
		require.Equal(t, &streams.SessionNoticeStartupModel{
			RecordedModel: "mock-smart", StartingModel: "mock-fast",
		}, event.SessionNotice.StartupModel)
	default:
		t.Fatal("explicit mock evidence did not produce a session notice")
	}

	invalid := acp.UpdateNotice(acp.NoticeSeverityWarning, "Recorded model differs")
	invalid.Notice.Meta = map[string]any{"startup_model": map[string]any{
		"recorded_model": "mock-smart", "starting_model": "mock-smart",
	}}
	a.handleACPUpdate(acp.SessionNotification{SessionId: "mock-thread", Update: invalid}, 2)
	select {
	case event := <-a.Updates():
		require.Nil(t, event.SessionNotice.StartupModel)
	default:
		t.Fatal("invalid evidence dropped the advisory")
	}
}
