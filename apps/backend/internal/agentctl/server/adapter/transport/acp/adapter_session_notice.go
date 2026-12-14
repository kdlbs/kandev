package acp

import (
	"context"
	"encoding/json"

	"github.com/coder/acp-go-sdk"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func (a *Adapter) sessionClientCapabilities() acp.ClientCapabilities {
	return clientCapabilitiesForAgent(a.agentID, a.cfg.ProviderGatewayAuth != nil,
		a.copilotNativeSessionEvents, a.cfg.SessionNotices)
}

func (a *Adapter) handleACPNotice(n acp.SessionNotification) {
	if !a.cfg.SessionNotices {
		return
	}
	notice := n.Update.Notice
	normalized := streams.SessionNotice{
		AgentType: a.agentID, Severity: string(notice.Severity),
		Title: notice.Title, Description: derefStr(notice.Description),
	}
	normalized.StartupModel = a.startupModelEvidence(*notice)
	a.routeACPNotice(n, newACPNoticeEvent(string(n.SessionId), normalized))
}

func (a *Adapter) startupModelEvidence(notice acp.SessionUpdateNotice) *streams.SessionNoticeStartupModel {
	evidence, ok := a.dialect.noticeStartupModelEvidence(notice)
	if !ok {
		return nil
	}
	return &evidence
}

func newACPNoticeEvent(sessionID string, notice streams.SessionNotice) *AgentEvent {
	normalized, ok := streams.NormalizeSessionNotice(notice)
	if !ok || sessionID == "" {
		return nil
	}
	return &AgentEvent{Type: streams.EventTypeSessionNotice, SessionID: sessionID, SessionNotice: &normalized}
}

func (a *Adapter) routeACPNotice(n acp.SessionNotification, notice *AgentEvent) {
	if notice == nil {
		return
	}
	a.mu.Lock()
	if a.closed || a.isLoadingSession {
		a.mu.Unlock()
		return
	}
	if a.sessionCreationPending || a.bindingCopilotNative {
		a.stampStartupNoticeOriginLocked(notice)
		staged := a.stageNativeBindingEventLocked(decodedCopilotNativeEvent{
			SessionID: notice.SessionID, Type: streams.EventTypeSessionNotice, notice: notice,
		})
		a.mu.Unlock()
		if staged {
			a.logACPNotice(n, notice)
		}
		return
	}
	active := a.sessionID == notice.SessionID
	a.mu.Unlock()
	if active {
		a.logACPNotice(n, notice)
		a.sendUpdate(*notice)
	}
}

// stampStartupNoticeOriginLocked binds a recognized startup model notice to
// the host operation that opened the current binding barrier. The operation is
// captured before asynchronous delivery, so a delayed receipt can still prove
// which startup attempt observed it. Callers hold a.mu.
func (a *Adapter) stampStartupNoticeOriginLocked(notice *AgentEvent) {
	if notice == nil || notice.SessionNotice == nil || notice.SessionNotice.StartupModel == nil {
		return
	}
	notice.OperationID = a.bindingStartupNoticeOrigin
}

// startupNoticeBindingOrigin returns the host attachment attempt that owns the
// session operation currently opening the native binding barrier. The value is
// captured from the operation context, never from provider data.
func startupNoticeBindingOrigin(ctx context.Context) string {
	attachment, ok := streams.MCPAttachmentContextFromContext(ctx)
	if !ok {
		return ""
	}
	return attachment.Attempt.AttemptID
}

func (a *Adapter) logACPNotice(n acp.SessionNotification, event *AgentEvent) {
	raw, _ := json.Marshal(n)
	if len(raw) > 0 {
		shared.LogRawEvent(shared.ProtocolACP, a.agentID, event.SessionID, "session_notification", raw)
	}
	shared.LogNormalizedEvent(shared.ProtocolACP, a.agentID, event.SessionID, event)
	shared.TraceProtocolEvent(a.getPromptTraceCtx(), shared.ProtocolACP, a.agentID, event.Type, raw, event)
}
