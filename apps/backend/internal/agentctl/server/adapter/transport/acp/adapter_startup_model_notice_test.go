package acp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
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

func newStartupNoticeBindingAdapter(t *testing.T) (*Adapter, *sessionRequestCaptureAgent) {
	t.Helper()
	a := NewAdapter(&shared.Config{
		AgentID: codexAgentID, WorkDir: t.TempDir(), SessionNotices: true,
	}, logger.Default())
	t.Cleanup(func() { _ = a.Close() })
	clientToAgentReader, clientToAgentWriter := io.Pipe()
	agentToClientReader, agentToClientWriter := io.Pipe()
	t.Cleanup(func() {
		_ = clientToAgentWriter.Close()
		_ = clientToAgentReader.Close()
		_ = agentToClientWriter.Close()
		_ = agentToClientReader.Close()
	})
	if err := a.Connect(clientToAgentWriter, agentToClientReader); err != nil {
		t.Fatalf("connect adapter: %v", err)
	}
	capture := &sessionRequestCaptureAgent{}
	capture.conn = acp.NewAgentSideConnection(capture, agentToClientWriter, clientToAgentReader)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.Initialize(ctx); err != nil {
		t.Fatalf("initialize adapter: %v", err)
	}
	a.mu.Lock()
	a.capabilities.SessionCapabilities.Resume = &acp.SessionResumeCapabilities{}
	a.mu.Unlock()
	return a, capture
}

func TestStartupModelWarningStagedResumeCarriesOperationOrigin(t *testing.T) {
	a, capture := newStartupNoticeBindingAdapter(t)
	ctx := streams.WithMCPAttachmentContext(context.Background(), streams.MCPAttachmentAttempt{
		AttemptID: "attachment-7",
	})
	notice := acp.UpdateNotice(acp.NoticeSeverityWarning, codexStartupWarning)
	capture.notifyBeforeResume = func() error {
		return capture.conn.SessionUpdate(ctx, acp.SessionNotification{
			SessionId: "codex-thread", Update: notice,
		})
	}
	require.NoError(t, a.ResumeSession(ctx, "codex-thread", nil))

	var notices []AgentEvent
	for _, event := range drainEvents(a) {
		if event.Type == streams.EventTypeSessionNotice {
			notices = append(notices, event)
		}
	}
	require.Len(t, notices, 1, "the staged resume warning must survive binding")
	require.Equal(t, "attachment-7", notices[0].OperationID)
	require.Equal(t, codexStartupWarning, notices[0].SessionNotice.Title)
	require.Equal(t, &streams.SessionNoticeStartupModel{
		RecordedModel: "gpt-6.2-sol", StartingModel: "gpt-6.1-sol",
	}, notices[0].SessionNotice.StartupModel)
	a.mu.RLock()
	remainingOrigin := a.bindingStartupNoticeOrigin
	a.mu.RUnlock()
	require.Empty(t, remainingOrigin, "successful binding clears staging identity")

	// An identical live warning after binding is not startup evidence.
	a.handleACPUpdate(acp.SessionNotification{SessionId: "codex-thread", Update: notice}, 1)
	select {
	case event := <-a.Updates():
		require.Equal(t, streams.EventTypeSessionNotice, event.Type)
		require.Empty(t, event.OperationID)
	default:
		t.Fatal("live warning after binding did not produce a session notice")
	}
}

func TestStartupModelWarningStagingOriginClearedOnFailedResume(t *testing.T) {
	a, capture := newStartupNoticeBindingAdapter(t)
	ctx := streams.WithMCPAttachmentContext(context.Background(), streams.MCPAttachmentAttempt{
		AttemptID: "attachment-7",
	})
	resumeErr := errors.New("resume failed")
	capture.resumeErr = resumeErr
	capture.notifyBeforeResume = func() error {
		return capture.conn.SessionUpdate(ctx, acp.SessionNotification{
			SessionId: "codex-thread",
			Update:    acp.UpdateNotice(acp.NoticeSeverityWarning, codexStartupWarning),
		})
	}
	require.Error(t, a.ResumeSession(ctx, "codex-thread", nil))
	a.mu.RLock()
	remainingOrigin := a.bindingStartupNoticeOrigin
	a.mu.RUnlock()
	require.Empty(t, remainingOrigin, "failed binding clears staging identity")
	for _, event := range drainEvents(a) {
		require.NotEqual(t, streams.EventTypeSessionNotice, event.Type,
			"a warning staged for a failed resume must not be delivered")
	}
}

func TestStartupModelWarningQueuedBeforeBindingStaysLive(t *testing.T) {
	a := NewAdapter(&shared.Config{
		AgentID: codexAgentID, WorkDir: t.TempDir(), SessionNotices: true,
	}, logger.Default())
	t.Cleanup(func() { _ = a.Close() })
	a.mu.Lock()
	a.sessionID = "codex-thread"
	a.bindingCopilotNative = true
	a.bindingStartupNoticeOrigin = "attachment-2"
	a.mu.Unlock()

	event := newACPNoticeEvent("codex-thread", streams.SessionNotice{
		AgentType: codexAgentID, Severity: streams.SessionNoticeWarning,
		Title: codexStartupWarning,
		StartupModel: &streams.SessionNoticeStartupModel{
			RecordedModel: "gpt-6.2-sol", StartingModel: "gpt-6.1-sol",
		},
	})
	require.NotNil(t, event)
	// The notice was queued before the restore opened its binding.
	a.routeACPNotice(acp.SessionNotification{SessionId: "codex-thread"}, event,
		noticeBindingSnapshot{})

	select {
	case got := <-a.Updates():
		require.Equal(t, streams.EventTypeSessionNotice, got.Type)
		require.Empty(t, got.OperationID,
			"a notice queued before binding must not take the restore's origin")
	default:
		t.Fatal("notice queued before binding was staged into the new operation")
	}
	a.mu.RLock()
	pending := len(a.pendingCopilotNative)
	a.mu.RUnlock()
	require.Zero(t, pending)
}

func TestStartupModelWarningQueuedDuringBindingKeepsCapturedOrigin(t *testing.T) {
	a := NewAdapter(&shared.Config{
		AgentID: codexAgentID, WorkDir: t.TempDir(), SessionNotices: true,
	}, logger.Default())
	t.Cleanup(func() { _ = a.Close() })
	a.mu.Lock()
	a.sessionID = "codex-thread"
	a.mu.Unlock()

	event := newACPNoticeEvent("codex-thread", streams.SessionNotice{
		AgentType: codexAgentID, Severity: streams.SessionNoticeWarning,
		Title: codexStartupWarning,
		StartupModel: &streams.SessionNoticeStartupModel{
			RecordedModel: "gpt-6.2-sol", StartingModel: "gpt-6.1-sol",
		},
	})
	require.NotNil(t, event)
	// The worker can run after the barrier closed, but the notice was queued
	// while the captured operation still owned it.
	a.routeACPNotice(acp.SessionNotification{SessionId: "codex-thread"}, event,
		noticeBindingSnapshot{staged: true, origin: "attachment-1"})

	select {
	case got := <-a.Updates():
		require.Equal(t, "attachment-1", got.OperationID)
	default:
		t.Fatal("staged notice queued during binding was not delivered")
	}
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
