package acpv2

import (
	"strconv"

	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
)

func contextWindowTurnID(promptGeneration uint64) string {
	if promptGeneration == 0 {
		return ""
	}
	return strconv.FormatUint(promptGeneration, 10)
}

// SetOpenCodePluginContextObserver receives a callback when the bound native
// session, turn, or native-takeover state changes.
func (a *Adapter) SetOpenCodePluginContextObserver(observer func()) {
	if a == nil || a.contextWindowOwnership == nil {
		return
	}
	a.contextWindowOwnership.SetObserver(observer)
}

// OpenCodePluginContextBinding returns the active root binding for plugin
// context measurements over ACP v2.
func (a *Adapter) OpenCodePluginContextBinding() (opencodeplugin.ContextWindowBinding, bool) {
	if a == nil || a.cfg == nil || a.cfg.AgentID != openCodeAgentID || a.contextWindowOwnership == nil {
		return opencodeplugin.ContextWindowBinding{}, false
	}
	return a.contextWindowOwnership.Binding()
}

func (a *Adapter) beginContextWindowTurn(sessionID string, promptGeneration uint64) uint64 {
	if a == nil || a.cfg == nil || a.cfg.AgentID != openCodeAgentID || a.contextWindowOwnership == nil {
		return 0
	}
	return a.contextWindowOwnership.BeginTurn(sessionID, contextWindowTurnID(promptGeneration))
}

func (a *Adapter) endContextWindowTurn(token uint64) {
	if a == nil || a.contextWindowOwnership == nil {
		return
	}
	a.contextWindowOwnership.EndTurn(token)
}

func (a *Adapter) markNativeContextWindow(sessionID string, promptGeneration uint64) {
	if a == nil || a.contextWindowOwnership == nil {
		return
	}
	a.contextWindowOwnership.MarkNativeReading(sessionID, contextWindowTurnID(promptGeneration))
}

func (a *Adapter) bindOpenCodePluginContextSession(sessionID string) {
	if a == nil || a.cfg == nil || a.cfg.AgentID != openCodeAgentID || a.contextWindowOwnership == nil {
		return
	}
	a.contextWindowOwnership.BindSession(sessionID)
}

func (a *Adapter) detachOpenCodePluginContextSession() {
	if a == nil || a.contextWindowOwnership == nil {
		return
	}
	a.contextWindowOwnership.DetachSession()
}

func (a *Adapter) revokeContextWindowOwnership() {
	if a == nil || a.contextWindowOwnership == nil {
		return
	}
	a.contextWindowOwnership.Close()
}
