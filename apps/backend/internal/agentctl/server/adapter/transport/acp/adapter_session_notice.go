package acp

import (
	"github.com/coder/acp-go-sdk"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func (a *Adapter) sessionClientCapabilities() acp.ClientCapabilities {
	caps := clientCapabilitiesForAgent(a.agentID, a.cfg.ProviderGatewayAuth != nil,
		a.copilotNativeSessionEvents, a.copilotSkillBudgetWarnings || a.cfg.SessionNotices)
	if a.cfg.SessionNotices {
		caps.Session.Notices = &acp.NoticeCapabilities{}
	}
	return caps
}

func (a *Adapter) handleACPNotice(sessionID string, notice *acp.SessionUpdateNotice) {
	if !a.cfg.SessionNotices {
		return
	}
	a.routeACPNotice(newACPNoticeEvent(sessionID, streams.SessionNotice{
		AgentType: a.agentID, Severity: string(notice.Severity),
		Title: notice.Title, Description: derefStr(notice.Description),
	}))
}

func newACPNoticeEvent(sessionID string, notice streams.SessionNotice) *AgentEvent {
	normalized, ok := streams.NormalizeSessionNotice(notice)
	if !ok || sessionID == "" {
		return nil
	}
	return &AgentEvent{Type: streams.EventTypeSessionNotice, SessionID: sessionID, SessionNotice: &normalized}
}

func (a *Adapter) routeACPNotice(notice *AgentEvent) {
	if notice == nil {
		return
	}
	a.mu.Lock()
	if a.closed || a.isLoadingSession {
		a.mu.Unlock()
		return
	}
	if a.sessionCreationPending || a.bindingCopilotNative {
		a.stageNativeBindingEventLocked(decodedCopilotNativeEvent{
			SessionID: notice.SessionID, Type: streams.EventTypeSessionNotice, notice: notice,
		})
		a.mu.Unlock()
		return
	}
	active := a.sessionID == notice.SessionID
	a.mu.Unlock()
	if active {
		a.sendUpdate(*notice)
	}
}
